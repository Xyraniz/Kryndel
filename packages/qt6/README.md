# Qt 6 native package for Kryndel

This is an early native integration prototype. It calls Qt's C++ libraries through the `kry_qt6` C ABI adapter; it does not start CPython or import PyQt6. It requires 45 base modules from the PyQt 6.11 module inventory. CMake also links Qt ActiveQt on Windows and Qt WebEngine on supported kits when their optional components are installed. The selected kit used to validate this prototype has ActiveQt but not WebEngine. WebEngine constructors and supported direct methods are generated from its optional PyQt SIP source; the selected Qt kit lacks WebEngine headers, so those bindings are not compiled or runtime-validated here.

## Build the adapter

Required build tools are CMake 3.21 or later, a C++17 compiler, and Qt 6.11 development packages for the 45 base modules listed in `native/CMakeLists.txt`. On Windows, install the matching Qt ActiveQt add-on to include QAxContainer; install the WebEngine add-on on any supported platform to include its available Core, Quick, and Widgets components. The bridge builds each module's constructor factory in a separate C++ translation unit so Qt modules with colliding global class names do not share headers in one translation unit. Qt Charts and Qt Graphs still produce duplicate `QAbstractSeries` RTTI sections when linked into the same MinGW adapter. The Windows MinGW and Linux builds pass a coexistence smoke test for QLineSeries construction, append, count, and distinct properties. Broader type behavior remains unverified. The adapter links its matching Qt runtime libraries, plus the platform plugins used by the application.

```powershell
cmake -S packages/qt6/native -B build/qt6 -G Ninja `
  -DCMAKE_CXX_COMPILER="C:/Qt/Tools/mingw1310_64/bin/g++.exe" `
  -DCMAKE_PREFIX_PATH="C:/Qt/6.11.0/mingw_64"
cmake --build build/qt6 --config Release
cmake --install build/qt6 --prefix dist/qt6
```

Use the compiler that matches the selected Qt kit. For MSVC, select the matching Visual Studio generator and Qt `msvc2022_64` prefix instead. Installation places the shared adapter and its C header in the chosen prefix. At runtime, make the adapter, its Qt shared libraries, and the platform plugins available to the application. Qt Test is included in the generated module bindings.

For a Windows MinGW kit, the verification script builds the adapter, runs the native CTest suite, builds the Kryndel CLI, and exercises slots, event dispatch, signal ordering, disconnect, Charts/Graphs coexistence, the application event loop, and application arguments against the resulting DLL. It uses the kit's compiler and Qt binaries only for the duration of the run. Supply paths to the installed Qt prefix and matching compiler. Ninja, CMake, and Go must also be on `PATH`.

```powershell
.\scripts\verify-qt6-windows.ps1 `
  -QtPrefix 'C:/Qt/6.11.0/mingw_64' `
  -Compiler 'C:/Qt/Tools/mingw1310_64/bin/g++.exe'
```

Use `-BuildDirectory` to reuse a build directory, `-Ninja` to select a Ninja executable, and `-Jobs` to adjust build parallelism. The verification build uses unoptimized C++ to reduce compilation time. The script requires the same Qt modules as the CMake build.

Add `-VerifyDeployment` to stage a copy with `windeployqt` and run the same smoke tests with the SDK removed from the process search paths. The script adds the offscreen platform plugin for testing and retains the generated `deployment-check-*` directory under the build directory. This checks the adapter's tested runtime paths. Applications using QML still need their own QML import scan and deployment configuration.

## Kryndel API

### Connect Qt signals to Qt slots

`connect_slot(runtime, sender, signal, receiver, slot, mode)` returns a connection
handle as `Result[Int, String]`. Use normalized signatures such as
`textChanged(QString)` and `setText(QString)`. The mode is `auto`, `direct`, or
`queued`. Direct delivery runs on the emitting thread and requires matching
object thread affinity. Queued delivery requires registered Qt argument types.
`disconnect_slot(runtime, handle)` returns `Result[Bool, String]`. Deleting either
object also releases the bridge's handle. Qt may still deliver calls already
queued before a disconnect. See [`../../examples/qt6_slots.kry`](../../examples/qt6_slots.kry).

The existing `connect` and `events` API remains available for polling signals in
Kryndel. Native slot connections do not invoke Kryndel functions directly.
After building the adapter, run `ctest --test-dir build/qt6 -C Release --output-on-failure`.

### Run the application event loop

After `start(runtime)`, `exec(runtime)` runs `QApplication::exec()` and returns its
exit code as `Result[Int, String]`. Closing the last window normally quits the
loop. `application_object(runtime)` returns a borrowed handle that can be used
as a receiver for native slots such as `quit()`. The runtime owns this object
and rejects attempts to delete or move it.

Use `start_with_args(runtime, ["my-app", "--example"])` to pass an explicit
argument list to Qt when starting the application. The first entry must be a
nonempty program name. Qt may consume its own options during initialization.
Arguments must be representable in the system's local encoding and cannot contain
NUL characters. Starting again with a new argument list returns an error.

`exec` blocks the calling Kryndel thread until Qt exits. Signal events captured
during the loop remain available through `events` or `dispatch_events` afterward.
Applications that need Kryndel handlers to run while the UI is active can use
the polling and dispatch API. The smoke test
[`application_exec_smoke.kry`](../../tests/qt6/application_exec_smoke.kry)
exercises a timer connected to the application's `quit()` slot.

`dispatch_events(runtime, wait_ms, maximum, handler)` polls the same signal
subscriptions and calls a `fn(QtSignalEvent) -> Nil` handler on the calling
Kryndel thread. It returns the number of events delivered as `Result[Int, String]`.
Each event contains `object_id`, the normalized `signal`, and a JSON array of
`args`. Handlers can use the Qt API after the poll returns. Events are delivered
in capture order across subscriptions. Concurrent emissions are ordered when
they enter the shared queue. See [`../../examples/qt6_events.kry`](../../examples/qt6_events.kry).

Use `wait_events(runtime, wait_ms, maximum)` to return as soon as a captured
signal is available, or when the timeout expires. An already queued signal
returns immediately. The timeout is limited to 0–30000 ms and the batch size
to 1–1000. A zero timeout processes pending Qt events without waiting.
`wait_dispatch_events` accepts the same arguments and handler as
`dispatch_events`. The handler runs after the native wait returns, so it can
call the Qt API and enqueue further signals. Repeat the call to keep processing
events. This uses a nested Qt event loop for each wait. It does not replace
`QApplication::exec()`, and native application `quit()` is not a stop signal
for this cooperative loop. Subscribe to a signal and stop calling the wait
when the handler receives it. See
[`../../tests/qt6/wait_dispatch_smoke.kry`](../../tests/qt6/wait_dispatch_smoke.kry).

`disconnect(runtime, object, signature)` removes all polling subscriptions for
that object and signal, including duplicate subscriptions. It discards their
pending events and returns `false` when the signal has no subscription. Other
signals and objects remain subscribed. Use `connect` to subscribe again.

Import `packages/qt6`, load the adapter with `open(path)`, and call `start` before creating objects. `constructors(runtime)`, `meta_classes(runtime)`, and `describe_class(runtime, name)` work before `start`: they list constructible classes, linked QObject meta-objects, and static Qt properties, invokable signatures, enums, and flags. `new` takes a Qt class name, constructor arguments encoded as a JSON array, and an optional parent handle (`0` means no parent); `new_default` uses an empty argument list. Unique class names accept their short form, such as `QPushButton`. When more than one module provides a constructible class with the same name, use the module-qualified name, such as `QtCharts.QChart` or `QtGraphs.QChart`. The generated factory covers constructible QObject, QWidget, QWindow, QLayout, and Qt 3D QNode classes with default or standard-parent constructors. For argument constructors, `new` tries generated native wrappers from public PyQt SIP declarations, then constructors registered in Qt's meta-object system with `Q_INVOKABLE`. Generated wrappers accept only signatures with supported JSON conversions. `get` and `set` access Qt properties. `call` invokes a public slot or `Q_INVOKABLE` method by its normalized C++ signature, with direct wrappers for selected C++ APIs described below. QObject arguments are JSON objects containing `object_id`. `connect` subscribes to a signal signature, and `events` processes GUI events and returns captured signals. `describe` returns the same meta-object data for a live QObject. Call `shutdown` before `close` to destroy managed objects on the application thread.

`call_static(runtime, "QtCore.QRegularExpression", "escape(QString)", "[\"a.b\"]")` calls a generated static method and returns a JSON string whose decoded value is `a\.b`. Use a module-qualified class name when Qt exposes the same class name from more than one module.

`value_types(runtime)` lists default-constructible Qt `Q_GADGET` types plus ordinary value classes with generated constructors or methods. `describe_value_type(runtime, name)` reports a gadget's static meta-object or the generated native method signatures before application startup. `value_new` creates a default `QtValue`; `value_new_args` selects a generated native constructor, for example `value_new_args(runtime, "QDate", "[2025, 12, 1]")`. `value_get` and `value_set` expose reflected gadget properties. `value_call` invokes reflected gadget methods or generated native methods on ordinary value types, for example `value_call(runtime, date, "year()", "[]")`. `value_describe` reports the reflected or generated method surface of a live value. Use `value_json` to pass a value handle to a Qt property or method, and `value_handle` to wrap a returned gadget handle. Ordinary values with a known JSON converter return their JSON shape; other generated value types return `{ "value_id": number, "type": string }` handles that can be passed to `value_call` or another compatible Qt method. Native bindings currently cover a selected set of ordinary values; this is not the complete PyQt value-type surface.

See [`../../examples/qt6_widgets.kry`](../../examples/qt6_widgets.kry) for a small Widgets application.

The bridge converts common Qt values at the JSON boundary: `QPoint`/`QPointF` and `QVector2D` use `{ "x": number, "y": number }`; `QVector3D`/`QVector4D` add `z` and `w`; `QLine`/`QLineF` use `x1`, `y1`, `x2`, and `y2`; `QSize`/`QSizeF` use `{ "width": number, "height": number }`; `QRect`/`QRectF` use `{ "x": number, "y": number, "width": number, "height": number }`; and `QMargins`/`QMarginsF` use the four named edges. `QGeoCoordinate` uses `latitude` and `longitude` fields with optional `altitude`; `QHostAddress` uses an IP address string; `QNetworkRequest` uses `{ "url": string, "headers": { ... } }`. `QColor` uses a Qt color name or hexadecimal string. `QDate`, `QTime`, `QDateTime`, and `QUrl` use ISO/string forms; `QRegularExpression` accepts a pattern or pattern/options object; `QUuid` uses a UUID string; `QImage`, `QPixmap`, and `QIcon` accept a file path or `{ "png_base64": "..." }`; `QFont` uses `QFont::toString()` format; `QKeySequence` uses PortableText; and `QByteArray` uses `{ "base64": "..." }`. `QJsonValue`, `QJsonObject`, and `QJsonArray` map to their corresponding JSON shapes. `QVariantMap`, `QVariantHash`, and maps of strings use JSON objects; QVariant map values retain their JSON types, while string-map values must be strings. Signed and unsigned 64-bit values use exact JSON numbers up to 9,007,199,254,740,991; larger values use decimal strings, which can also be passed as inputs. `QVariant` accepts and returns supported JSON scalars, objects, arrays, or null. Meta-object enum arguments accept a key name or integer and return as an integer. Values returned from Qt use the corresponding shape.

The adapter also has direct operations for common widget geometry, container, file, settings, and ActiveX APIs. Widgets support `move`, `resize`, `setGeometry`, size constraints, and geometry getters. Layouts and composites include `QGridLayout.addWidget`, `QFormLayout.addRow`, `QWidget.setLayout`, `QMainWindow` central/menu/toolbars/docks, `QStackedWidget.addWidget`, `QSplitter.addWidget`, `QScrollArea.setWidget`, `QGraphicsScene.addWidget`, `QGraphicsView.setScene`, `QTextEdit.setDocument`, `QWizard.addPage`, undo views, button groups, tabs, menus, and toolbar actions. Item widgets support simple string entries with `QListWidget.addItem`, `QTreeWidget.addTopLevelItem`, and `QTableWidget.setCellText`/`cellText`; these helpers avoid exposing Qt's non-QObject item handles. When ActiveQt is linked, `QAxObject` and `QAxWidget` support control selection, dynamic calls, sub-object queries, property bags, and verbs. `QIODevice` supports basic open/read/write/seek/close calls with `QByteArray` values; `QSettings` supports key access and sync; `QFileSystemWatcher` supports path registration; and `QProcess` exposes captured stdout/stderr. Calls still use Qt signatures, for example `call(runtime, layout, "addWidget(QWidget*)", "[...]")`.

`QVariant` arguments use JSON values directly. For example, `QTabBar.setTabData(int,QVariant)` accepts an object and `tabData(int)` returns that object as JSON.

## Current coverage

The [generated PyQt 6.11.0 API inventory](api_inventory.json) records 52 modules, 1,444 classes, 2,452 constructor signatures, 23,529 method signatures, 2,860 signal signatures, 1,137 enum declarations, and 9,892 documented enum values. The adapter links 45 base modules and conditionally links ActiveQt and WebEngine, has 94 explicit partial constructor entries, checks 1,256 default-factory candidates, and probes 1,318 classes for Qt meta-objects. Qt-registered invokable constructors are discovered at runtime. `constructors(runtime)` is the exact list available for a built adapter. The inventory is a reference for follow-up work, not an implementation coverage claim. The generator uses only Python's standard library during development; neither Python nor PyQt is needed by Kryndel applications.

The SIP-based native generator currently emits 10,048 direct QObject method overload wrappers across 48 modules, 5,963 ordinary Qt value method wrappers across 75 shards, 944 QObject argument-constructor variants across 61 shards, and 1,168 ordinary value constructor variants across 73 shards. Value-method wrappers were generated for 455 value classes; the runtime advertises only Qt types that are copyable and registered with `QMetaType`. Passing a Qt value as an argument also requires default construction so the bridge can extract it from `QVariant`. These generated constructors and methods cover mapped native JSON conversions, including primitives, common Qt values, 64-bit integers, `QVariant`, variant and string maps, Qt enums and flags, QObject handles, and common Qt lists. Unsupported signatures are omitted. These counts describe a generated partial native surface, not every documented PyQt constructor, method, or overload.

To regenerate, download the release's [`module_index.html`](https://riverbankcomputing.com/static/Docs/PyQt6/module_index.html) and [`sip-classes.html`](https://riverbankcomputing.com/static/Docs/PyQt6/sip-classes.html), then run `tools/generate_inventory.py --modules-html <path> --classes-html <path> --include-signatures --cache-dir <cache-path>`. Class documentation pages are downloaded into the cache and reused on later runs. The script checks the pinned documentation version, writes the API inventory, generates the shared constructor interface, and writes one module-specific default constructor factory source under `native/generated_modules/` for each linked module. To regenerate direct method and argument-constructor sources from the PyQt 6.11.0 source distribution, run `tools/generate_native_methods.py --sip-root <path-to-pyqt-6.11.0/sip>`; pass `--extra-sip-root <path-to-addon/sip>` once for each separately distributed PyQt add-on, including WebEngine when its source declarations are available. The generator maps documented Python union aliases such as `bytes | QByteArray` and `datetime.datetime | QDateTime` to their typed C++ declarations. It writes separate QObject method, QObject constructor, ordinary value method, and ordinary value constructor shards, which the adapter's CMake project includes.

Qt meta-object reflection exposes properties, signals, enums, slots, methods, and constructors explicitly marked invokable by Qt. Most public C++ methods are not reflected. The selected Qt kit exposes meta-objects for 469 non-QObject types, while generated direct bindings currently cover methods on 455 value classes and constructors for copyable registered values. Other non-QObject APIs, constructors, and types still need bindings. The value converters listed above cover only a small common subset; other supported values are returned as typed handles. This package is not complete PyQt6 coverage. See [`../../docs/qt6-native.md`](../../docs/qt6-native.md) for the completion requirements and gaps.
