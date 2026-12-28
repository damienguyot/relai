// Module Qt de relai : cycle de vie du runtime, file d'etat et de frames,
// exports C vers le plugin Go. L'injection des panneaux, le pont de commandes,
// les diagnostics et la pastille de direct vivent dans leurs modules dedies.
// Compile avec MSVC 2019 + Qt 5.15.2 (memes DLL que le client TS3).
#include <windows.h>
#include "qt_contract_generated.h"

#include <atomic>
#include <chrono>
#include <condition_variable>
#include <cstring>
#include <functional>
#include <mutex>
#include <thread>
#include <vector>

#include <QApplication>
#include <QCoreApplication>
#include <QDialog>
#include <QEvent>
#include <QJsonDocument>
#include <QJsonObject>
#include <QMetaObject>
#include <QMutex>
#include <QMutexLocker>
#include <QPointer>
#include <QThread>
#include <QTimer>
#include <QWidget>

#include "frame_guard.h"
#include "frame_renderer.h"
#include "i18n.h"
#include "qt_bridge.h"
#include "qt_diagnostics.h"
#include "qt_e2e.h"
#include "qt_panels.h"
#include "qt_shared.h"
#include "toolbar_actions.h"
#include "stream_actions.h"

static QTimer* g_timer = nullptr;
static QTimer* g_frameTimer = nullptr;

// Threads d'attente du thread GUI : suivis et arretes/joins avant le
// dechargement de la DLL (sinon un thread survivant s'execute dans du code
// demappe = use-after-free) et arretes pendant relaiqt_shutdown.
static std::mutex g_workerMutex;
static std::condition_variable g_workerCv;
static std::atomic<bool> g_workersStop{false};
static std::atomic<bool> g_shuttingDown{false};
static std::atomic<bool> g_probeRunning{false};
static std::thread g_startThread;
static std::thread g_probeThread;

static std::atomic<QObject*> g_guiContext{nullptr};
static std::mutex g_guiPostMutex;
static std::vector<std::function<void()>> g_pendingGuiActions;

static QMutex g_stateMutex;
static QString g_pendingState;
static bool g_statePending = false;

// Toutes les taches GUI posterieures au demarrage passent par g_guiContext,
// enfant de qApp detruit synchronement au shutdown : ses evenements en file et
// ses timers enfants sont annules avant que Go ne decharge la DLL. Les actions
// utilisateur demandees avant la creation du contexte (show_stream, options)
// sont conservees dans g_pendingGuiActions puis rejouees au demarrage.
static bool postToGui(const std::function<void()>& fn, bool queueIfNotReady = false) {
    std::lock_guard<std::mutex> lock(g_guiPostMutex);
    if (g_shuttingDown.load())
        return false;
    if (QObject* ctx = g_guiContext.load())
        return QMetaObject::invokeMethod(ctx, fn, Qt::QueuedConnection);
    if (queueIfNotReady)
        g_pendingGuiActions.push_back(fn);
    return queueIfNotReady;
}

static QMutex g_frameMutex;
static std::vector<unsigned char> g_frameBuf;
static int g_frameW = 0;
static int g_frameH = 0;
static quint64 g_frameSeq = 0;
static quint64 g_frameSeen = 0;
// Double tampon QImage possede par le thread GUI (cree et libere avec le
// runtime) : evite une allocation/copie Qt de 8,3 Mo par image 1080p.
static relaiqt::FrameRenderer* g_frameRenderer = nullptr;

static void applyPendingState() {
    QString json;
    {
        QMutexLocker lock(&g_stateMutex);
        if (!g_statePending)
            return;
        json = g_pendingState;
        g_statePending = false;
    }
    QJsonParseError err{};
    const QJsonDocument doc = QJsonDocument::fromJson(json.toUtf8(), &err);
    if (err.error != QJsonParseError::NoError || !doc.isObject()) {
        qtLog(QStringLiteral("etat Qt invalide: ") + err.errorString());
        return;
    }
    if (doc.object().value(QLatin1String(qt_contract::kViewingId)).toString().isEmpty() && g_frameRenderer)
        g_frameRenderer->clear();
    qtApplyStateToPanels(doc.object());
}

static void pollFrame() {
    QImage img;
    {
        QMutexLocker lock(&g_frameMutex);
        if (g_frameSeq == g_frameSeen || g_frameW <= 0 || g_frameH <= 0)
            return;
        g_frameSeen = g_frameSeq;
        const int w = g_frameW;
        const int h = g_frameH;
        size_t bytes = 0;
        if (!relaiqt::validateFrameSize(w, h, &bytes) || g_frameBuf.size() < bytes)
            return;
        if (!g_frameRenderer)
            g_frameRenderer = new relaiqt::FrameRenderer();
        img = g_frameRenderer->render(g_frameBuf.data(), w, h);
        if (img.isNull())
            return;
    }
    qtApplyFrameToPanels(img);
}

static bool waitWorkerInterval(int ms) {
    std::unique_lock<std::mutex> lock(g_workerMutex);
    return g_workerCv.wait_for(lock, std::chrono::milliseconds(ms), []() { return g_workersStop.load(); });
}

static void stopWorkers() {
    {
        std::lock_guard<std::mutex> lock(g_workerMutex);
        g_workersStop.store(true);
    }
    g_workerCv.notify_all();
    std::thread start;
    std::thread probe;
    {
        std::lock_guard<std::mutex> lock(g_workerMutex);
        if (g_startThread.joinable())
            start = std::move(g_startThread);
        if (g_probeThread.joinable())
            probe = std::move(g_probeThread);
    }
    if (start.joinable())
        start.join();
    if (probe.joinable())
        probe.join();
}

static bool invokeWhenGuiReady(const std::function<void()>& fn, int attempts) {
    for (int i = 0; i < attempts; ++i) {
        if (g_workersStop.load() || g_shuttingDown.load())
            return false;
        QCoreApplication* app = QCoreApplication::instance();
        if (app && QMetaObject::invokeMethod(app, fn, Qt::QueuedConnection))
            return true;
        if (waitWorkerInterval(100))
            return false;
    }
    return false;
}

static void startOnGuiThread() {
    if (g_shuttingDown.load())
        return;
    qtLog(QStringLiteral("Qt %1, QApplication trouve").arg(QString::fromLatin1(qVersion())));
    std::vector<std::function<void()>> pendingActions;
    {
        std::lock_guard<std::mutex> lock(g_guiPostMutex);
        if (!g_guiContext.load() && qApp)
            g_guiContext.store(new QObject(qApp));
        pendingActions.swap(g_pendingGuiActions);
    }
    qtInjectPanels();
    qtE2eStart();
    if (!g_timer) {
        g_timer = new QTimer(qApp);
        g_timer->setInterval(600);
        QObject::connect(g_timer, &QTimer::timeout, qApp, []() { qtInjectPanels(); });
        g_timer->start();
    }
    if (!g_frameTimer) {
        g_frameTimer = new QTimer(qApp);
        // 8 ms precis : un timer a 33 ms plafonnait l'affichage a ~30 fps et
        // perdait des images des flux TS6 a 40/60 fps (le poll ne copie que
        // lorsqu'une nouvelle trame est disponible).
        g_frameTimer->setTimerType(Qt::PreciseTimer);
        g_frameTimer->setInterval(relaiqt::kFramePollIntervalMs);
        QObject::connect(g_frameTimer, &QTimer::timeout, qApp, []() { pollFrame(); });
        g_frameTimer->start();
    }
    applyPendingState();
    for (const auto& action : pendingActions)
        postToGui(action);
}

static void scheduleOnGuiThread() {
    {
        std::lock_guard<std::mutex> lock(g_workerMutex);
        if (g_startThread.joinable())
            return;
        g_workersStop.store(false);
        g_startThread = std::thread([]() {
            if (!invokeWhenGuiReady([]() { startOnGuiThread(); }, 600) && !g_workersStop.load() &&
                !g_shuttingDown.load()) {
                qtLog(QStringLiteral("QApplication introuvable"));
            }
        });
    }
}

static void clearDeferredRuntimeState() {
    {
        QMutexLocker lock(&g_stateMutex);
        g_statePending = false;
        g_pendingState.clear();
    }
    {
        QMutexLocker lock(&g_frameMutex);
        g_frameBuf.clear();
        g_frameW = 0;
        g_frameH = 0;
        g_frameSeq = 0;
        g_frameSeen = 0;
    }
    if (g_frameRenderer) {
        g_frameRenderer->clear();
        delete g_frameRenderer;
        g_frameRenderer = nullptr;
    }
    qtResetDiagnosticsAfterShutdown();
}

static void shutdownOnGuiThread() {
    g_shuttingDown.store(true);
    stopWorkers();
    qtE2eStop();
    if (g_timer) {
        g_timer->stop();
        delete g_timer;
        g_timer = nullptr;
    }
    if (g_frameTimer) {
        g_frameTimer->stop();
        delete g_frameTimer;
        g_frameTimer = nullptr;
    }
    qtShutdownPanels();
    qtToolbarShutdown();
    QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
    {
        std::lock_guard<std::mutex> lock(g_guiPostMutex);
        g_pendingGuiActions.clear();
        if (QObject* ctx = g_guiContext.exchange(nullptr))
            delete ctx;
    }
    clearDeferredRuntimeState();
    qtLog(QStringLiteral("shutdown termine"));
}

extern "C" __declspec(dllexport) int relaiqt_shutdown() {
    g_shuttingDown.store(true);
    stopWorkers();
    QCoreApplication* app = QCoreApplication::instance();
    if (!app) {
        // Application deja detruite : ne toucher ni aux QObject enfants ni aux
        // widgets injectes, mais oublier tout pointeur ou etat non possede.
        g_timer = nullptr;
        g_frameTimer = nullptr;
        qtE2eForgetAfterAppDestroyed();
        qtToolbarForgetAfterAppDestroyed();
        {
            std::lock_guard<std::mutex> lock(g_guiPostMutex);
            g_pendingGuiActions.clear();
            g_guiContext.store(nullptr);
        }
        clearDeferredRuntimeState();
        return 0;
    }
    if (QThread::currentThread() == app->thread()) {
        shutdownOnGuiThread();
    } else {
        QMetaObject::invokeMethod(
            app, []() { shutdownOnGuiThread(); }, Qt::BlockingQueuedConnection);
    }
    return 0;
}

extern "C" __declspec(dllexport) int relaiqt_init(const char* dataDir, const char* ts3Version) {
    g_shuttingDown.store(false);
    g_workersStop.store(false);
    qtSetDataDir(QString::fromUtf8(dataDir ? dataDir : ""));
    qtToolbarSetTs3Version(ts3Version);
    qtLog(QStringLiteral("init dataDir=") + qtDataDir() + QStringLiteral(" ts3Version=") +
          QString::fromUtf8(ts3Version ? ts3Version : ""));
    scheduleOnGuiThread();
    return 0;
}

extern "C" __declspec(dllexport) void relaiqt_set_state(const char* json) {
    const QString s = QString::fromUtf8(json ? json : "");
    {
        QMutexLocker lock(&g_stateMutex);
        g_pendingState = s;
        g_statePending = true;
    }
    // Si le contexte GUI n'est pas encore pret (ou shutdown en cours), l'etat
    // reste en attente et sera applique par startOnGuiThread ou ignore.
    postToGui([]() { applyPendingState(); });
}

extern "C" __declspec(dllexport) void relaiqt_set_frame(int w, int h, const void* data) {
    size_t bytes = 0;
    if (!data || !relaiqt::validateFrameSize(w, h, &bytes))
        return;
    try {
        QMutexLocker lock(&g_frameMutex);
        g_frameBuf.resize(bytes);
        std::memcpy(g_frameBuf.data(), data, bytes);
        g_frameW = w;
        g_frameH = h;
        ++g_frameSeq;
    } catch (...) {
        // Ne jamais laisser une exception traverser la frontiere C vers Go.
        QMutexLocker lock(&g_frameMutex);
        g_frameBuf.clear();
        g_frameW = 0;
        g_frameH = 0;
    }
}

extern "C" __declspec(dllexport) void relaiqt_show_stream() {
    postToGui([]() { qtShowPanelTab(QStringLiteral("stream")); }, true);
}

extern "C" __declspec(dllexport) void relaiqt_show_info() {
    postToGui([]() { qtShowPanelTab(QStringLiteral("info")); }, true);
}

extern "C" __declspec(dllexport) void relaiqt_open_options(const char* stateJson) {
    const QString s = QString::fromUtf8(stateJson ? stateJson : "");
    postToGui(
        [s]() {
            const QJsonObject st = QJsonDocument::fromJson(s.toUtf8()).object();
            runOptionsFlow(qtFindMainWindow(), st);
        },
        true);
}

extern "C" __declspec(dllexport) void relaiqt_request_quit() {
    postToGui(
        []() {
            const auto topLevels = QApplication::topLevelWidgets();
            for (QWidget* w : topLevels) {
                if (w && w->isVisible() && qobject_cast<QDialog*>(w))
                    w->close();
            }
            QPointer<QWidget> mainWindow = qtFindMainWindow();
            if (!mainWindow)
                return;
            QTimer::singleShot(80, mainWindow, [mainWindow]() {
                if (mainWindow)
                    mainWindow->close();
            });
        },
        true);
}

extern "C" __declspec(dllexport) int relaiqt_probe(const char* outPath) {
    const QString path = QString::fromUtf8(outPath ? outPath : "");
    std::unique_lock<std::mutex> lock(g_workerMutex);
    if (g_probeRunning.load())
        return 0;
    if (g_probeThread.joinable()) {
        // Le thread precedent a termine (g_probeRunning false) : join rapide.
        std::thread old = std::move(g_probeThread);
        lock.unlock();
        old.join();
        lock.lock();
    }
    g_workersStop.store(false);
    g_probeRunning.store(true);
    g_probeThread = std::thread([path]() {
        struct Done {
            ~Done() {
                g_probeRunning.store(false);
            }
        } done;
        for (int i = 0; i < 600; ++i) {
            if (g_workersStop.load() || g_shuttingDown.load())
                return;
            if (g_guiContext.load()) {
                const bool posted = postToGui([path]() {
                    QObject* ctx = g_guiContext.load();
                    if (!ctx || g_shuttingDown.load())
                        return;
                    QTimer::singleShot(3000, ctx, [path]() { qtDumpTreeTo(path); });
                });
                if (posted)
                    return;
            }
            if (waitWorkerInterval(100))
                return;
        }
    });
    return 0;
}

BOOL APIENTRY DllMain(HMODULE, DWORD, LPVOID) {
    return TRUE;
}
