#pragma once

#include <QtCore/QMetaMethod>
#include <QtCore/QCoreApplication>
#include <QtCore/QEventLoop>
#include <QtCore/QObject>
#include <QtCore/QPointer>
#include <QtCore/QTimer>
#include <QtCore/QVariant>
#include <algorithm>
#include <atomic>
#include <deque>
#include <limits>
#include <map>
#include <memory>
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
                bool senderDestroyed, const std::atomic_bool &active) {
        std::lock_guard<std::mutex> lock(mutex);
        if (!active.load()) return;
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
        if (waiter && !wakePosted) {
            wakePosted = true;
            QMetaObject::invokeMethod(waiter, &QEventLoop::quit, Qt::QueuedConnection);
        }
    }

    // Called on the application thread. The mutex also protects the waiter's
    // lifetime while a signal is being captured on another thread.
    void wait(int milliseconds) {
        // Keep the UI responsive even when the signal queue stays nonempty.
        QCoreApplication::processEvents(QEventLoop::AllEvents);
        QEventLoop loop;
        QTimer timer;
        timer.setSingleShot(true);
        QObject::connect(&timer, &QTimer::timeout, &loop, &QEventLoop::quit);
        {
            std::lock_guard<std::mutex> lock(mutex);
            if (!events.empty()) return;
            waiter = &loop;
            wakePosted = false;
        }
        timer.start(milliseconds);
        loop.exec();
        {
            std::lock_guard<std::mutex> lock(mutex);
            waiter = nullptr;
            wakePosted = false;
        }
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

    void remove(qint64 id, const QByteArray &signature = {}) {
        std::lock_guard<std::mutex> lock(mutex);
        events.erase(std::remove_if(events.begin(), events.end(), [id, &signature](const SignalEvent &event) {
            return event.objectId == id && (signature.isEmpty() || event.signature == signature);
        }), events.end());
    }

    void clear() {
        std::lock_guard<std::mutex> lock(mutex);
        events.clear();
    }

private:
    std::mutex mutex;
    std::deque<SignalEvent> events;
    QEventLoop *waiter = nullptr;
    bool wakePosted = false;
};

struct CaptureState {
    qint64 objectId;
    QByteArray signature;
    QList<QMetaType> types;
    QPointer<QObject> senderGuard;
    bool destroyedSignal;
    SignalQueue &destination;
    std::atomic_bool active{true};

    CaptureState(QObject *sender, const QMetaMethod &signal, qint64 id, SignalQueue &queue)
        : objectId(id), signature(signal.methodSignature()), senderGuard(sender),
          destroyedSignal(signal.enclosingMetaObject() == &QObject::staticMetaObject && signal.name() == "destroyed"),
          destination(queue) {
        for (int i = 0; i < signal.parameterCount(); ++i) types.append(signal.parameterMetaType(i));
    }
};

// One receiver outlives individual connections, including direct calls already in flight.
class SignalHub final : public QObject {
public:
    bool full() {
        std::lock_guard<std::mutex> lock(mutex);
        return next >= capacity();
    }

    int add(const std::shared_ptr<CaptureState> &state) {
        std::lock_guard<std::mutex> lock(mutex);
        if (next >= capacity()) return -1;
        const int token = next++;
        states.emplace(token, state);
        return token;
    }

    void remove(int token) {
        std::lock_guard<std::mutex> lock(mutex);
        states.erase(token);
    }

    int qt_metacall(QMetaObject::Call call, int method, void **args) override {
        method = QObject::qt_metacall(call, method, args);
        if (method >= 0 && call == QMetaObject::InvokeMetaMethod) {
            std::shared_ptr<CaptureState> state;
            {
                std::lock_guard<std::mutex> lock(mutex);
                const auto it = states.find(method);
                if (it != states.end()) state = it->second;
            }
            // QObject clears existing weak pointers before emitting destroyed().
            if (state) state->destination.append(state->objectId, state->signature, state->types, args,
                state->destroyedSignal && state->senderGuard.isNull(), state->active);
            return -1;
        }
        return method;
    }

private:
    // Qt stores the method index of an index-based connection in 16 bits.
    static int capacity() { return std::numeric_limits<quint16>::max() - QObject::staticMetaObject.methodCount() + 1; }
    std::mutex mutex;
    std::map<int, std::shared_ptr<CaptureState>> states;
    int next = 0;
};

class SignalCapture final {
public:
    SignalCapture(QObject *sender, const QMetaMethod &signal, qint64 id, SignalQueue &queue, SignalHub &hub)
        : state(std::make_shared<CaptureState>(sender, signal, id, queue)), receiver(hub) {
        token = receiver.add(state);
        if (token < 0) return;
        connection = QMetaObject::connect(sender, signal.methodIndex(), &receiver,
            QObject::staticMetaObject.methodCount() + token, Qt::DirectConnection);
        if (!connection) receiver.remove(token);
    }
    ~SignalCapture() {
        state->active.store(false);
        QObject::disconnect(connection);
        if (token >= 0) receiver.remove(token);
    }
    bool valid() const { return bool(connection); }
    bool matches(const QByteArray &name) const { return state->signature == name; }

private:
    std::shared_ptr<CaptureState> state;
    SignalHub &receiver;
    int token = -1;
    QMetaObject::Connection connection;
};

} // namespace kry_qt6
