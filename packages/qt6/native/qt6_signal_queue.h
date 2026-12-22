#pragma once

#include <QtCore/QMetaMethod>
#include <QtCore/QObject>
#include <QtCore/QPointer>
#include <QtCore/QVariant>
#include <algorithm>
#include <deque>
#include <mutex>
#include <vector>

namespace kry_qt6 {

struct SignalEvent {
    qint64 objectId;
    QByteArray signature;
    QList<QVariant> arguments;
    QList<QPointer<QObject>> objectArguments;
};

class SignalQueue {
public:
    void append(qint64 id, const QByteArray &signature, const QList<QMetaType> &types, void **args,
                bool senderDestroyed) {
        std::lock_guard<std::mutex> lock(mutex);
        SignalEvent event{id, signature, {}, {}};
        event.arguments.reserve(types.size());
        event.objectArguments.reserve(types.size());
        for (qsizetype i = 0; i < types.size(); ++i) {
            const QMetaType type = types.at(i);
            if (type.id() == QMetaType::QVariant) event.arguments.append(*static_cast<QVariant *>(args[i + 1]));
            else event.arguments.append(type.isValid() ? QVariant(type, args[i + 1]) : QVariant());
            const QVariant &value = event.arguments.back();
            event.objectArguments.append(!senderDestroyed && value.metaType().flags().testFlag(QMetaType::PointerToQObject)
                ? QPointer<QObject>(value.value<QObject *>()) : QPointer<QObject>());
        }
        events.push_back(std::move(event));
    }

    std::vector<SignalEvent> take(int maximum) {
        std::lock_guard<std::mutex> lock(mutex);
        std::vector<SignalEvent> result;
        while (!events.empty() && static_cast<int>(result.size()) < maximum) {
            auto &event = events.front();
            for (qsizetype i = 0; i < event.arguments.size(); ++i) {
                if (event.arguments[i].metaType().flags().testFlag(QMetaType::PointerToQObject)) {
                    event.arguments[i] = QVariant::fromValue(event.objectArguments[i].data());
                }
            }
            result.push_back(std::move(events.front()));
            events.pop_front();
        }
        return result;
    }

    void remove(qint64 id) {
        std::lock_guard<std::mutex> lock(mutex);
        events.erase(std::remove_if(events.begin(), events.end(), [id](const SignalEvent &event) {
            return event.objectId == id;
        }), events.end());
    }

    void clear() {
        std::lock_guard<std::mutex> lock(mutex);
        events.clear();
    }

private:
    std::mutex mutex;
    std::deque<SignalEvent> events;
};

// Qt's index-based connection lets the receiver copy arguments for a runtime signal.
class SignalCapture final : public QObject {
public:
    SignalCapture(QObject *sender, const QMetaMethod &signal, qint64 id, SignalQueue &queue)
        : objectId(id), signature(signal.methodSignature()), senderGuard(sender),
          destroyedSignal(signal.enclosingMetaObject() == &QObject::staticMetaObject && signal.name() == "destroyed"),
          destination(queue) {
        for (int i = 0; i < signal.parameterCount(); ++i) types.append(signal.parameterMetaType(i));
        connection = QMetaObject::connect(sender, signal.methodIndex(), this,
            QObject::staticMetaObject.methodCount(), Qt::DirectConnection);
    }

    ~SignalCapture() override { QObject::disconnect(connection); }
    bool valid() const { return bool(connection); }

    int qt_metacall(QMetaObject::Call call, int method, void **args) override {
        method = QObject::qt_metacall(call, method, args);
        if (method >= 0 && call == QMetaObject::InvokeMetaMethod) {
            // QObject clears existing weak pointers before emitting destroyed().
            if (method == 0) destination.append(objectId, signature, types, args, destroyedSignal && senderGuard.isNull());
            --method;
        }
        return method;
    }

private:
    qint64 objectId;
    QByteArray signature;
    QList<QMetaType> types;
    QPointer<QObject> senderGuard;
    bool destroyedSignal;
    SignalQueue &destination;
    QMetaObject::Connection connection;
};

} // namespace kry_qt6
