#pragma once

#include <QtCore/QMetaMethod>
#include <QtCore/QObject>
#include <QtCore/QString>

namespace kry_qt6 {

inline QMetaObject::Connection connectMethods(QObject *sender, const QString &signal,
                                               QObject *receiver, const QString &slot,
                                               Qt::ConnectionType type, QString *error) {
    if (!sender || !receiver || signal.isEmpty() || slot.isEmpty() ||
        signal.contains(QChar(u'\0')) || slot.contains(QChar(u'\0'))) {
        *error = QStringLiteral("connect_slot requires live objects and non-empty signatures without NUL characters");
        return {};
    }
    const QByteArray signalName = QMetaObject::normalizedSignature(signal.toUtf8().constData());
    const QByteArray slotName = QMetaObject::normalizedSignature(slot.toUtf8().constData());
    const int signalIndex = sender->metaObject()->indexOfSignal(signalName.constData());
    const int slotIndex = receiver->metaObject()->indexOfMethod(slotName.constData());
    if (signalIndex < 0 || slotIndex < 0) {
        *error = QStringLiteral("connect_slot signal or receiver method was not found");
        return {};
    }
    const QMetaMethod signalMethod = sender->metaObject()->method(signalIndex);
    const QMetaMethod slotMethod = receiver->metaObject()->method(slotIndex);
    if ((slotMethod.methodType() == QMetaMethod::Method && slotMethod.access() != QMetaMethod::Public) ||
        !QMetaObject::checkConnectArgs(signalMethod, slotMethod)) {
        *error = QStringLiteral("connect_slot signatures are incompatible or the method is not public");
        return {};
    }
    if (type == Qt::DirectConnection && sender->thread() != receiver->thread()) {
        *error = QStringLiteral("direct connections require objects with the same thread affinity");
        return {};
    }
    if (type == Qt::QueuedConnection || (type == Qt::AutoConnection && sender->thread() != receiver->thread())) {
        for (int i = 0; i < signalMethod.parameterCount(); ++i) {
            if (!signalMethod.parameterMetaType(i).isValid()) {
                *error = QStringLiteral("queued signal argument type is not registered");
                return {};
            }
        }
    }
    const auto connection = QObject::connect(sender, signalMethod, receiver, slotMethod, type);
    if (!connection) *error = QStringLiteral("Qt could not establish the connection");
    return connection;
}

} // namespace kry_qt6
