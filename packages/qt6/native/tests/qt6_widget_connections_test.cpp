#include "../qt6_connections.h"

#include <QtWidgets/QApplication>
#include <QtWidgets/QLabel>
#include <QtWidgets/QLineEdit>
#include <cstdio>

int main(int argc, char **argv) {
    QApplication app(argc, argv);
    QLineEdit input;
    QLabel label;
    QString error;
    auto connection = kry_qt6::connectMethods(&input, "textChanged(QString)", &label, "setText(QString)", Qt::AutoConnection, &error);
    if (!connection) {
        std::fprintf(stderr, "connect failed: %s\n", error.toUtf8().constData());
        return 1;
    }
    input.setText(QString::fromUtf8("á🙂"));
    if (label.text() != input.text() || !QObject::disconnect(connection)) return 1;
    input.setText("disconnected");
    return label.text() == QString::fromUtf8("á🙂") ? 0 : 1;
}
