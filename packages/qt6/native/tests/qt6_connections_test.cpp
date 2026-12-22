#include "../qt6_connections.h"

#include <QtCore/QCoreApplication>
#include <QtCore/QEvent>
#include <QtCore/QPointer>
#include <QtCore/QThread>
#include <QtCore/QTimer>
#include <cstdio>
#include <stdexcept>

static void require(bool condition, const char *message) {
    if (!condition) throw std::runtime_error(message);
}

int main(int argc, char **argv) {
    QCoreApplication app(argc, argv);
    try {
        QTimer sender, receiver;
        receiver.start(60000);
        QString error;
        auto direct = kry_qt6::connectMethods(&sender, "timeout()", &receiver, "stop()", Qt::DirectConnection, &error);
        require(bool(direct), "direct connection failed");
        require(QMetaObject::invokeMethod(&sender, "timeout", Qt::DirectConnection), "signal invocation failed");
        require(!receiver.isActive(), "direct slot was not called");
        require(QObject::disconnect(direct), "direct disconnect failed");

        receiver.start(60000);
        auto queued = kry_qt6::connectMethods(&sender, "timeout()", &receiver, "stop()", Qt::QueuedConnection, &error);
        require(bool(queued), "queued connection failed");
        QMetaObject::invokeMethod(&sender, "timeout", Qt::DirectConnection);
        require(receiver.isActive(), "queued slot ran synchronously");
        QCoreApplication::processEvents();
        require(!receiver.isActive(), "queued slot was not delivered");
        require(QObject::disconnect(queued), "queued disconnect failed");
        receiver.start(60000);
        QMetaObject::invokeMethod(&sender, "timeout", Qt::DirectConnection);
        QCoreApplication::processEvents();
        require(receiver.isActive(), "disconnected slot was called");
        require(!kry_qt6::connectMethods(&sender, "timeout()", &receiver, "start(int)", Qt::AutoConnection, &error), "incompatible signatures accepted");
        require(!kry_qt6::connectMethods(&sender, "missing()", &receiver, "stop()", Qt::AutoConnection, &error), "missing signal accepted");
        require(!kry_qt6::connectMethods(&sender, QString::fromLatin1("timeout()\0x", 11), &receiver, "stop()", Qt::AutoConnection, &error), "NUL signature accepted");

        QObject named;
        QPointer<QObject> deferred = new QObject;
        auto shorter = kry_qt6::connectMethods(&named, "objectNameChanged(QString)", deferred, "deleteLater()", Qt::AutoConnection, &error);
        require(bool(shorter), "slot with fewer arguments failed");
        named.setObjectName("changed");
        QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
        require(deferred.isNull(), "receiver was not deleted");

        QThread worker;
        auto *remote = new QTimer;
        remote->moveToThread(&worker);
        require(!kry_qt6::connectMethods(&sender, "timeout()", remote, "stop()", Qt::DirectConnection, &error), "cross-thread direct connection accepted");
        auto cross = kry_qt6::connectMethods(&sender, "timeout()", remote, "stop()", Qt::AutoConnection, &error);
        require(bool(cross), "cross-thread auto connection failed");
        worker.start();
        QMetaObject::invokeMethod(remote, [remote] { remote->start(60000); }, Qt::BlockingQueuedConnection);
        QMetaObject::invokeMethod(&sender, "timeout", Qt::DirectConnection);
        bool active = true;
        QMetaObject::invokeMethod(remote, [&] { active = remote->isActive(); remote->moveToThread(app.thread()); }, Qt::BlockingQueuedConnection);
        worker.quit();
        worker.wait();
        delete remote;
        require(!active, "cross-thread queued slot was not delivered");
        require(!QObject::disconnect(cross), "destroyed receiver remained connected");
    } catch (const std::exception &error) {
        std::fprintf(stderr, "%s\n", error.what());
        return 1;
    }
    return 0;
}
