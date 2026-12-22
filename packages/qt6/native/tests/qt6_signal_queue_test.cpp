#include "../qt6_signal_queue.h"
#include <QtCore/QCoreApplication>
#include <QtCore/QTimer>
#include <array>
#include <cstdio>
#include <thread>

int main(int argc, char **argv) {
    QCoreApplication app(argc, argv);
    kry_qt6::SignalQueue queue;
    QObject first, second;
    QTimer timer;
    auto signal = [](QObject &object, const char *name) {
        return object.metaObject()->method(object.metaObject()->indexOfSignal(name));
    };
    kry_qt6::SignalCapture a(&first, signal(first, "objectNameChanged(QString)"), 1, queue);
    kry_qt6::SignalCapture b(&second, signal(second, "objectNameChanged(QString)"), 2, queue);
    kry_qt6::SignalCapture c(&timer, signal(timer, "timeout()"), 3, queue);
    auto require = [](bool ok, const char *message) {
        if (!ok) std::fprintf(stderr, "%s\n", message);
        return ok;
    };
    if (!require(a.valid() && b.valid() && c.valid(), "capture failed")) return 1;
    second.setObjectName("one");
    first.setObjectName("two");
    QMetaObject::invokeMethod(&timer, "timeout", Qt::DirectConnection);
    second.setObjectName("four");
    auto firstBatch = queue.take(2);
    auto secondBatch = queue.take(2);
    if (!require(firstBatch.size() == 2 && secondBatch.size() == 2, "batch size")) return 1;
    if (!require(firstBatch[0].objectId == 2 && firstBatch[0].arguments[0].toString() == "one" &&
                 firstBatch[1].objectId == 1 && secondBatch[0].objectId == 3 &&
                 secondBatch[0].arguments.isEmpty() && secondBatch[1].objectId == 2 &&
                 secondBatch[1].arguments[0].toString() == "four", "emission order")) return 1;
    std::thread worker([&] {
        QMetaObject::invokeMethod(&first, "objectNameChanged", Qt::DirectConnection, Q_ARG(QString, "worker"));
    });
    worker.join();
    auto remote = queue.take(1);
    if (!require(remote.size() == 1 && remote[0].objectId == 1 &&
                 remote[0].arguments[0].toString() == "worker", "worker capture")) return 1;
    first.setObjectName("remove");
    second.setObjectName("keep");
    queue.remove(1);
    auto remaining = queue.take(10);
    if (!require(remaining.size() == 1 && remaining[0].objectId == 2, "remove affected another object")) return 1;
    kry_qt6::SignalCapture pointerCapture(&first, signal(first, "destroyed(QObject*)"), 4, queue);
    if (!require(pointerCapture.valid(), "pointer capture failed")) return 1;
    auto *target = new QObject;
    QMetaObject::invokeMethod(&first, "destroyed", Qt::DirectConnection, Q_ARG(QObject *, target));
    delete target;
    auto pointer = queue.take(1);
    if (!require(pointer.size() == 1 && pointer[0].arguments[0].value<QObject *>() == nullptr,
                 "deleted signal argument remained live")) return 1;
    auto *dying = new QObject;
    kry_qt6::SignalCapture destroyedCapture(dying, signal(*dying, "destroyed(QObject*)"), 5, queue);
    delete dying;
    auto destroyed = queue.take(1);
    if (!require(destroyed.size() == 1 && destroyed[0].arguments[0].value<QObject *>() == nullptr,
                 "destroyed signal retained its sender")) return 1;
    std::vector<std::thread> workers;
    for (int workerId = 0; workerId < 4; ++workerId) {
        workers.emplace_back([&, workerId] {
            for (int i = 0; i < 250; ++i) {
                const QString value = QString::number(workerId) + ":" + QString::number(i);
                QMetaObject::invokeMethod(&first, "objectNameChanged", Qt::DirectConnection, Q_ARG(QString, value));
            }
        });
    }
    for (auto &thread : workers) thread.join();
    auto concurrent = queue.take(1000);
    if (!require(concurrent.size() == 1000, "concurrent events lost")) return 1;
    std::array<int, 4> next{};
    for (const auto &event : concurrent) {
        const QStringList parts = event.arguments[0].toString().split(':');
        if (!require(parts.size() == 2, "invalid concurrent event")) return 1;
        const int workerId = parts[0].toInt();
        if (!require(workerId >= 0 && workerId < 4 && parts[1].toInt() == next[workerId]++,
                     "per-thread emission order changed")) return 1;
    }
    return 0;
}
