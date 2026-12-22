import unittest
import re
from pathlib import Path

from generate_inventory import header_available
from generate_native_methods import method_available


class HeaderAvailabilityTests(unittest.TestCase):
    def test_windows_only_header(self):
        self.assertEqual(header_available("QtCore", "QWinEventNotifier"),
                         "#if defined(_WIN32) && __has_include(<QtCore/QWinEventNotifier>)")
        self.assertEqual(header_available("QtCore", "QObject"),
                         "#if __has_include(<QtCore/QObject>)")

    def test_generated_sources_use_the_guard(self):
        native = Path(__file__).resolve().parents[1] / "native"
        header = "#include <QtCore/QWinEventNotifier>"
        guard = header_available("QtCore", "QWinEventNotifier") + "\n" + header
        sources = [path for path in native.glob("generated*/*.cpp")
                   if header in path.read_text(encoding="utf-8")]
        self.assertTrue(sources)
        for path in sources:
            with self.subTest(path=path.name):
                self.assertIn(guard, path.read_text(encoding="utf-8"))

    def test_windows_only_process_methods(self):
        macro = "KRY_QT6_NATIVE_METHODS_QTCORE_QProcess"
        path = Path(__file__).resolve().parents[1] / "native/generated_methods/qt6_methods_qtcore_2.cpp"
        source = path.read_text(encoding="utf-8")
        for name in ("nativeArguments", "setNativeArguments"):
            guard = method_available("QProcess", name, macro)
            self.assertEqual(guard, f"#if defined({macro}) && defined(_WIN32)")
            self.assertRegex(source, rf'if \(signature == QLatin1String\("{name}\([^\n]*\)"\)\) \{{[^#]*{re.escape(guard)}\n')
        self.assertEqual(method_available("QProcess", "arguments", macro), f"#ifdef {macro}")


if __name__ == "__main__":
    unittest.main()
