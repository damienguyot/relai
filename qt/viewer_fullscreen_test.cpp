// Test headless (QPA offscreen) du mode Plein ecran du viewer de stream :
// action Plein ecran du menu contextuel, overlay dans la fenetre TeamSpeak,
// bouton Quitter en haut a droite, suivi du redimensionnement et restauration.
#include "frame_guard.h"
#include "frame_renderer.h"
#include "i18n.h"
#include "qt_shared.h"
#include "stream_page.h"
#include "stream_tab_label.h"
#include "theme.h"
#include "widgets.h"

#include <QAction>
#include <QApplication>
#include <QCheckBox>
#include <QComboBox>
#include <QStackedWidget>
#include <QContextMenuEvent>
#include <QCoreApplication>
#include <QDateTime>
#include <QEvent>
#include <QEventLoop>
#include <QFile>
#include <QJsonArray>
#include <QJsonObject>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QMenu>
#include <QMouseEvent>
#include <QPlainTextEdit>
#include <QPointer>
#include <QPushButton>
#include <QScrollArea>
#include <QScrollBar>
#include <QSlider>
#include <QSpinBox>
#include <QSplitter>
#include <QTabBar>
#include <QTabWidget>
#include <QTemporaryDir>
#include <QTimer>
#include <QVBoxLayout>
#include <QWidget>

#include <cstdio>
#include <cstring>

QStringList g_commands;
QList<QJsonObject> g_payloads;
QString qtCommand(const QString& cmd, const QJsonObject& payload) {
    g_commands.append(cmd);
    g_payloads.append(payload);
    if (cmd == QStringLiteral("video_info")) {
        return QStringLiteral("{\"decoder\":\"ffmpeg (H.264)\",\"tlsVersion\":\"DTLS 1.2\","
                              "\"bitrateKbps\":5432.1,\"packetLossPct\":1.25,"
                              "\"frameTimeAvgMs\":25.0,\"frameTimeJitterMs\":2.5,"
                              "\"retransmitPct\":3.5,\"decodeTimeMs\":4.2,"
                              "\"packetsReceived\":123456,\"bytesReceived\":2621440,"
                              "\"packetsRetransmitted\":42,\"bytesRetransmitted\":2048}");
    }
    if (cmd == QStringLiteral("stream_stats")) {
        return QStringLiteral(
            "{\"active\":true,\"fps\":60,\"bitrate\":2500000,\"codec\":\"av1\",\"backend\":\"ddagrab-native\","
            "\"samples\":["
            "{\"t\":1000,\"captured\":60,\"encoded\":60,\"sent\":59,\"paused\":0,"
            "\"dropped\":0,\"bnw\":0,\"skipped\":0,\"audio\":0,\"viewed\":0,"
            "\"peers\":1,\"pending\":0,\"capturedTotal\":60,\"encodedTotal\":60,\"sentTotal\":59,"
            "\"sentBytesTotal\":800000,\"bitrateKbps\":2500.5,\"frameTimeMs\":16.7},"
            "{\"t\":2000,\"captured\":60,\"encoded\":60,\"sent\":60,\"paused\":0,"
            "\"dropped\":1,\"bnw\":0,\"skipped\":0,\"audio\":0,\"viewed\":0,"
            "\"peers\":1,\"pending\":0,\"capturedTotal\":120,\"encodedTotal\":120,\"sentTotal\":119,"
            "\"sentBytesTotal\":1600000,\"bitrateKbps\":2498.0,\"frameTimeMs\":16.9}]}");
    }
    return QStringLiteral("{}");
}
QString g_testDataDir;
QString qtDataDir() {
    return g_testDataDir;
}
void qtLog(const QString&) {}
bool qtDebugMarker(const QString&) {
    return false;
}
bool runShareDialog(QWidget*, const QJsonObject&, const QJsonObject&, QJsonObject*) {
    return false;
}
bool runOptionsDialog(QWidget*, const QJsonObject&, bool*, bool*, bool*, bool*, QString*, QString*, QString*, bool*) {
    return false;
}

namespace {

int failures = 0;

void check(bool cond, const char* label) {
    if (cond) {
        std::printf("OK %s\n", label);
    } else {
        std::printf("FAIL %s\n", label);
        ++failures;
    }
    std::fflush(stdout);
}

struct ViewerTestContext {
    QWidget host;
    Theme theme;
    StreamPageUi* page = nullptr;
    QJsonObject state;
    qint64 streamStartMs = 0;
    QWidget* video = nullptr;
};

void testStreamTabLabels() {
    check(streamTabLabel(QStringLiteral("1.2.1"), QString(), true) == QStringLiteral("Stream (Relai v1.2.1)"),
          "onglet Stream avec version Relai");
    check(streamTabLabel(QStringLiteral("1.2.1"), QStringLiteral("1.3.0"), true) ==
              QStringLiteral("Stream (Relai v1.2.1 - Mise à jour disponible sur GitHub (v1.3.0))"),
          "onglet Stream avec alerte de mise a jour");
    check(streamTabLabel(QStringLiteral("1.2.1"), QStringLiteral("1.3.0"), false) ==
              QStringLiteral("Stream (Relai v1.2.1)"),
          "alerte masquee quand l'option est desactivee");
    check(streamTabLabel(QString(), QStringLiteral("1.3.0"), true) == QStringLiteral("Stream"),
          "onglet Stream sans version");
    i18n::setPreference(QStringLiteral("en"));
    check(streamTabLabel(QStringLiteral("1.2.1"), QStringLiteral("1.3.0"), true) ==
              QStringLiteral("Stream (Relai v1.2.1 - Update available on GitHub (v1.3.0))"),
          "alerte de mise a jour traduite en anglais");
    i18n::setPreference(QStringLiteral("fr"));
}

void initViewerPage(ViewerTestContext& ctx, qint64 streamStartMs) {
    ctx.streamStartMs = streamStartMs;
    ctx.host.resize(1000, 700);
    ctx.theme.content = QColor(QStringLiteral("#202430"));
    ctx.theme.chrome = QColor(QStringLiteral("#171a22"));
    ctx.theme.text = QColor(QStringLiteral("#f0f2f5"));
    ctx.theme.selectedText = ctx.theme.text;
    ctx.theme.accent = QColor(QStringLiteral("#3b82f6"));
    ctx.theme.border = QColor(QStringLiteral("#3a3f4b"));
    ctx.theme.muted = QColor(QStringLiteral("#9aa0aa"));
    ctx.theme.card = QColor(QStringLiteral("#262b38"));

    ctx.page = createStreamPage(&ctx.host, ctx.theme);
    ctx.page->page()->setGeometry(ctx.host.rect());
    ctx.host.show();

    ctx.state[QStringLiteral("connected")] = true;
    ctx.state[QStringLiteral("viewingId")] = QStringLiteral("s1");
    ctx.state[QStringLiteral("viewName")] = QStringLiteral("Flux test");
    ctx.state[QStringLiteral("viewStatus")] = QStringLiteral("Lecture");
    ctx.state[QStringLiteral("audioMuted")] = false;
    ctx.state[QStringLiteral("volume")] = 80;
    ctx.state[QStringLiteral("shareAudioDefault")] = false;
    ctx.state[QStringLiteral("excludeTeamSpeak")] = true;
    ctx.state[QStringLiteral("publishActive")] = false;
    ctx.state[QStringLiteral("streams")] = QJsonArray{
        QJsonObject{{QStringLiteral("id"), QStringLiteral("s1")},
                    {QStringLiteral("label"), QStringLiteral("Flux test - streamer1")},
                    {QStringLiteral("name"), QStringLiteral("Flux test")},
                    {QStringLiteral("clientId"), 25},
                    {QStringLiteral("streamer"), QStringLiteral("streamer1")}},
    };
    ctx.state[QStringLiteral("requests")] = QJsonArray();
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
}

void testInitialTabsAndTitle(ViewerTestContext& ctx) {
    auto* tabBar0 = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    check(tabBar0 && tabBar0->count() == 2 && tabBar0->tabText(1) == QStringLiteral("streamer1: Flux test"),
          "titre d'onglet stream = pseudo TeamSpeak + titre");
    const QString htmlName = QStringLiteral("<img src=\"file:///\\\\partage/inject\">");
    const QJsonObject s1Stream = ctx.state.value(QStringLiteral("streams")).toArray().at(0).toObject();
    QJsonObject hostile = ctx.state;
    hostile[QStringLiteral("viewingId")] = QStringLiteral("s2");
    hostile[QStringLiteral("streams")] = QJsonArray{
        s1Stream,
        QJsonObject{{QStringLiteral("id"), QStringLiteral("s2")},
                    {QStringLiteral("name"), htmlName},
                    {QStringLiteral("clientId"), 26},
                    {QStringLiteral("streamer"), QStringLiteral("mallory")}},
    };
    updateStreamPage(ctx.page, hostile);
    QCoreApplication::processEvents();
    auto* bar = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    const QString createdTip = bar && bar->count() > 2 ? bar->tabToolTip(2) : QString();
    check(createdTip.contains(QStringLiteral("&lt;img")) && !createdTip.contains(QStringLiteral("<img")),
          "infobulle d'onglet stream : HTML du titre echappe a la creation");
    hostile[QStringLiteral("streams")] = QJsonArray{
        s1Stream,
        QJsonObject{{QStringLiteral("id"), QStringLiteral("s2")},
                    {QStringLiteral("name"), QStringLiteral("<b>x</b>")},
                    {QStringLiteral("clientId"), 26},
                    {QStringLiteral("streamer"), QStringLiteral("mallory")}},
    };
    updateStreamPage(ctx.page, hostile);
    QCoreApplication::processEvents();
    const QString updatedTip = bar && bar->count() > 2 ? bar->tabToolTip(2) : QString();
    check(updatedTip.contains(QStringLiteral("&lt;b&gt;")) && !updatedTip.contains(QStringLiteral("<b>")),
          "infobulle d'onglet stream : HTML du titre echappe a la mise a jour");
    updateStreamPage(ctx.page, ctx.state);
    ctx.page->closeStreamTabById(QStringLiteral("s2"));
    QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
    QCoreApplication::processEvents();
    auto* list0 = ctx.page->page()->findChild<QListWidget*>(QStringLiteral("relaiStreamList"));
    check(list0 && list0->count() == 1 && list0->item(0)->text() == QStringLiteral("streamer1: Flux test"),
          "titre dans la liste des streams = pseudo + nom (comme l'onglet)");
    check(ctx.page->page()->findChild<QLabel*>(QStringLiteral("relaiStreamTitle")) == nullptr,
          "titre Stream et logo retires de l'en-tete");
}

void testFrameGuardAndRenderer() {
    size_t frameBytes = 0;
    check(relaiqt::validateFrameSize(1920, 1080, &frameBytes) && frameBytes == 1920u * 1080u * 4u,
          "frame_guard accepte 1080p");
    check(relaiqt::validateFrameSize(7680, 2160, &frameBytes), "frame_guard accepte 7680x2160 (16,6 Mpx)");
    check(!relaiqt::validateFrameSize(0, 1080, &frameBytes) && !relaiqt::validateFrameSize(-1, 1080, &frameBytes) &&
              !relaiqt::validateFrameSize(8193, 1080, &frameBytes) &&
              !relaiqt::validateFrameSize(7680, 4320, &frameBytes) &&
              !relaiqt::validateFrameSize(2147483647, 2147483647, &frameBytes) &&
              !relaiqt::validateFrameSize(65536, 65536, &frameBytes),
          "frame_guard rejette dimensions invalides, hors bornes et debordement");
    volatile int pollLimitMs = 8;
    check(relaiqt::kFramePollIntervalMs <= pollLimitMs, "polling des trames <= 8 ms (pas de plafond a 30 fps)");
    constexpr int rw = 4;
    constexpr int rh = 3;
    unsigned char pixels[rw * rh * 4];
    unsigned char pixels2[rw * rh * 4];
    for (int i = 0; i < rw * rh * 4; ++i) {
        pixels[i] = static_cast<unsigned char>(i * 7 + 1);
        pixels2[i] = static_cast<unsigned char>(255 - i * 5);
    }
    relaiqt::FrameRenderer renderer;
    QImage first = renderer.render(pixels, rw, rh);
    bool flipOk = first.width() == rw && first.height() == rh && first.format() == QImage::Format_RGB32;
    for (int y = 0; flipOk && y < rh; ++y) {
        const unsigned char* src = pixels + static_cast<size_t>(rh - 1 - y) * rw * 4;
        flipOk = std::memcmp(first.constScanLine(y), src, static_cast<size_t>(rw) * 4) == 0;
    }
    check(flipOk, "FrameRenderer convertit BGRA bas-en-haut en QImage RGB32");
    const unsigned char* firstBits = first.constBits();
    QImage second = renderer.render(pixels, rw, rh);
    check(second.constBits() != firstBits, "FrameRenderer alterne deux emplacements");
    QImage third = renderer.render(pixels, rw, rh);
    const bool sharedPreserved =
        std::memcmp(first.constScanLine(0), pixels + static_cast<size_t>(rh - 1) * rw * 4, rw * 4) == 0;
    check(third.constBits() != firstBits && third.constBits() != second.constBits() && sharedPreserved,
          "FrameRenderer remplace un emplacement encore partage sans corrompre l'image detenue");

    renderer.clear();
    QImage a = renderer.render(pixels, rw, rh);
    const unsigned char* pa = a.constBits();
    QImage b = renderer.render(pixels, rw, rh);
    a = QImage();
    QImage c = renderer.render(pixels2, rw, rh);
    const bool bStable = std::memcmp(b.constScanLine(0), pixels + static_cast<size_t>(rh - 1) * rw * 4, rw * 4) == 0;
    const bool cFresh = std::memcmp(c.constScanLine(0), pixels2 + static_cast<size_t>(rh - 1) * rw * 4, rw * 4) == 0;
    check(c.constBits() == pa && bStable && cFresh, "FrameRenderer reutilise sans allocation l'emplacement libere");
    const QImage resized = renderer.render(pixels, 2, 2);
    check(resized.width() == 2 && resized.height() == 2 && renderer.render(nullptr, 2, 2).isNull() &&
              renderer.render(pixels, 8193, 1).isNull() && renderer.render(pixels, 65536, 65536).isNull(),
          "FrameRenderer gere le redimensionnement et les sources/dimensions invalides");
}

bool testVideoAndFullscreen(ViewerTestContext& ctx) {
    QWidget* video = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiVideoWidget"));
    check(video != nullptr, "VideoWidget present");
    if (!video)
        return false;
    ctx.video = video;
    QWidget* playerPage = video->parentWidget();
    check(playerPage != nullptr && playerPage->findChildren<QPushButton*>().isEmpty() &&
              playerPage->findChildren<QCheckBox*>().isEmpty() && playerPage->findChildren<QSlider*>().isEmpty(),
          "barre de controles du player retiree");

    QContextMenuEvent fsMenuEvent(QContextMenuEvent::Mouse, QPoint(20, 20), video->mapToGlobal(QPoint(20, 20)));
    QApplication::sendEvent(video, &fsMenuEvent);
    QCoreApplication::processEvents();
    QWidget* fsMenu = video->findChild<QWidget*>(QStringLiteral("relaiViewerContextMenu"));
    QAction* fsBtn = fsMenu ? fsMenu->findChild<QAction*>(QStringLiteral("relaiViewerMenuFullscreen")) : nullptr;
    check(fsBtn != nullptr && fsBtn->text() == QString::fromUtf8("Plein \xC3\xA9"
                                                                 "cran"),
          "action Plein ecran presente dans le menu contextuel");
    if (!fsBtn)
        return false;
    fsBtn->trigger();
    QCoreApplication::processEvents();
    QWidget* overlay = ctx.host.findChild<QWidget*>(QStringLiteral("relaiViewerOverlay"));
    QPushButton* exitBtn = ctx.host.findChild<QPushButton*>(QStringLiteral("relaiViewerExitFullscreen"));
    check(overlay != nullptr && overlay->isVisible(), "overlay plein ecran visible dans la fenetre TeamSpeak");
    if (!overlay || !exitBtn)
        return false;
    check(overlay->geometry() == ctx.host.rect(), "overlay couvre la page TeamSpeak");
    check(video->parentWidget() == overlay, "viewer reparente dans l'overlay");
    check(video->geometry() == overlay->rect(), "viewer maximise dans l'overlay");
    check(exitBtn->isVisible() && exitBtn->isEnabled() &&
              exitBtn->text() == QString::fromUtf8("Quitter le plein \xC3\xA9"
                                                   "cran"),
          "bouton quitter le plein ecran visible");
    check(exitBtn->geometry().top() == 16 && exitBtn->geometry().right() == overlay->width() - 17,
          "bouton quitter en haut a droite");

    ctx.host.resize(1280, 800);
    ctx.page->page()->setGeometry(ctx.host.rect());
    QCoreApplication::processEvents();
    check(overlay->geometry() == ctx.host.rect(), "overlay suit le redimensionnement de la fenetre");
    check(exitBtn->geometry().right() == overlay->width() - 17,
          "bouton quitter reste ancre en haut a droite apres redimensionnement");

    QPointer<QWidget> overlayGuard(overlay);
    exitBtn->click();
    QCoreApplication::processEvents();
    QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
    check(overlayGuard.isNull() || !overlayGuard->isVisible(), "overlay retire apres clic sur quitter");
    check(video->parentWidget() != overlay && ctx.page->page()->isAncestorOf(video),
          "viewer restaure dans la page Stream");
    check(video->parentWidget() && video->parentWidget()->layout() != nullptr,
          "viewer restaure dans son contenu defilable");
    check(video->isVisible(), "viewer visible apres restauration");
    return true;
}

bool testPublishHeaderControls(ViewerTestContext& ctx) {
    auto findButton = [&](const QString& text, bool startsWith = false) -> QPushButton* {
        for (QPushButton* b : ctx.page->page()->findChildren<QPushButton*>()) {
            if (startsWith ? b->text().startsWith(text) : b->text() == text)
                return b;
        }
        return nullptr;
    };
    QPushButton* share = findButton(QString::fromUtf8("Commencer un stream"));
    QPushButton* pause = findButton(QString::fromUtf8("Mettre le stream en pause"));
    QPushButton* stop = findButton(QString::fromUtf8("Arrêter le stream"));
    QPushButton* options = findButton(QString::fromUtf8("Réglages..."));
    check(share && pause && stop && options, "boutons d'en-tete trouves");
    if (!share || !pause || !stop || !options)
        return false;
    auto* tabBar = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    auto centerY = [](QWidget* w) { return w->mapTo(w->parentWidget(), QPoint(0, w->height() / 2)).y(); };
    check(tabBar && share->parentWidget() == tabBar->parentWidget() &&
              options->parentWidget() == tabBar->parentWidget() &&
              share->parentWidget()->objectName() == QStringLiteral("relaiStreamTabRow"),
          "controles de partage inline dans la ligne d'onglets");
    check(tabBar && qAbs(centerY(share) - centerY(tabBar)) <= 2 && qAbs(centerY(options) - centerY(tabBar)) <= 2,
          "controles de partage alignes verticalement avec les onglets");
    check(pause->text() == QString::fromUtf8("Mettre le stream en pause") &&
              stop->text() == QString::fromUtf8("Arrêter le stream"),
          "libelles Pause et Arreter renommes");
    check(stop->styleSheet().contains(QStringLiteral("#ed4245")), "bouton Arreter le stream avec fond rouge");
    check(pause->styleSheet().isEmpty(), "bouton Pause sans fond rouge personnalise");
    check(share->isVisible() && !pause->isVisible() && !stop->isVisible(),
          "hors publication : Commencer visible, Pause/Arreter masques");
    ctx.state[QStringLiteral("publishActive")] = true;
    ctx.state[QStringLiteral("publishStatus")] = QStringLiteral("En direct");
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    check(!share->isVisible() && pause->isVisible() && stop->isVisible(),
          "en publication : Commencer masque, Pause/Arreter visibles");
    check(stop->minimumHeight() == pause->minimumHeight() && stop->maximumHeight() == pause->maximumHeight() &&
              stop->height() == pause->height() && stop->height() == options->height(),
          "hauteur du bouton Arreter le stream alignee sur les autres controles");
    check(pause->text() == QString::fromUtf8("Mettre le stream en pause"),
          "libelle Mettre le stream en pause en direct");
    ctx.state[QStringLiteral("publishPaused")] = true;
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    check(pause->text() == QString::fromUtf8("Reprendre le stream") && !share->isVisible() && stop->isVisible(),
          "publication en pause : Reprendre le stream visible, Commencer masque");
    return true;
}

void testPlayerErrorMessage(ViewerTestContext& ctx) {
    auto* video = ctx.page->page()->findChild<VideoWidget*>(QStringLiteral("relaiVideoWidget"));
    if (!video) {
        check(false, "VideoWidget present pour le message d'erreur");
        return;
    }
    QJsonObject errored = ctx.state;
    errored[QStringLiteral("viewStatus")] =
        QString::fromUtf8("Erreur : impossible d'établir une connexion P2P :( (err: candidat ICE obsolete)");
    updateStreamPage(ctx.page, errored);
    QCoreApplication::processEvents();
    check(video->errorMessage() ==
              QString::fromUtf8("Erreur : impossible d'établir une connexion P2P :( (err: candidat ICE obsolete)"),
          "message d'erreur affiche dans le lecteur");
    QJsonObject recovered = ctx.state;
    recovered[QStringLiteral("viewStatus")] = QStringLiteral("Lecture");
    updateStreamPage(ctx.page, recovered);
    QCoreApplication::processEvents();
    check(video->errorMessage().isEmpty(), "message d'erreur efface quand la lecture reprend");
}

bool testVideoInfoWindow(ViewerTestContext& ctx) {
    // Fenetre "Information video" depuis le menu contextuel du viewer.
    g_commands.clear();
    g_payloads.clear();
    QContextMenuEvent infoMenuEvent(QContextMenuEvent::Mouse, QPoint(20, 20), ctx.video->mapToGlobal(QPoint(20, 20)));
    QApplication::sendEvent(ctx.video, &infoMenuEvent);
    QCoreApplication::processEvents();
    QWidget* infoMenu = ctx.video->findChild<QWidget*>(QStringLiteral("relaiViewerContextMenu"));
    auto* infoBtn = infoMenu ? infoMenu->findChild<QAction*>(QStringLiteral("relaiViewerMenuVideoInfo")) : nullptr;
    check(infoBtn != nullptr && infoBtn->text() == QString::fromUtf8("Information vid\xC3\xA9"
                                                                     "o"),
          "action Information video presente dans le menu contextuel");
    if (!infoBtn)
        return false;
    infoBtn->trigger();
    QCoreApplication::processEvents();
    QWidget* infoWin = ctx.host.findChild<QWidget*>(QStringLiteral("relaiVideoInfoWindow"));
    check(infoWin != nullptr && infoWin->isVisible() &&
              infoWin->windowTitle() == QString::fromUtf8("Information vid\xC3\xA9"
                                                          "o"),
          "fenetre Information video ouverte");
    if (!infoWin)
        return false;
    auto infoText = [&](const char* name) {
        QLabel* label = infoWin->findChild<QLabel*>(QString::fromLatin1(name));
        return label ? label->text() : QString();
    };
    check(infoText("relaiVideoInfoBitrate") == QStringLiteral("5.43 Mb/s") &&
              infoText("relaiVideoInfoDecoder") == QStringLiteral("ffmpeg (H.264)") &&
              infoText("relaiVideoInfoTlsVersion") == QStringLiteral("DTLS 1.2"),
          "debit, decodeur et version TLS affiches");
    check(infoText("relaiVideoInfoPacketLoss") == QStringLiteral("1.25 %") &&
              infoText("relaiVideoInfoRetransmitRate") == QStringLiteral("3.50 %") &&
              infoText("relaiVideoInfoDecodeTime") == QStringLiteral("4.20 ms"),
          "perte, retransmission et temps de decodage affiches");
    check(infoText("relaiVideoInfoPacketsReceived") == QStringLiteral("123456") &&
              infoText("relaiVideoInfoBytesReceived") == QStringLiteral("2.50 MB") &&
              infoText("relaiVideoInfoPacketsRetransmitted") == QStringLiteral("42") &&
              infoText("relaiVideoInfoBytesRetransmitted") == QStringLiteral("2.0 KB"),
          "compteurs et tailles recus/retransmis affiches");
    check(infoText("relaiVideoInfoFrameTime") ==
              QString::fromUtf8("\xC2\xB1") + QStringLiteral("2.5 ms (moy. 25.0 ms)"),
          "fluctuation frametime affichee");
    check(g_commands.contains(QStringLiteral("video_info")), "commande video_info envoyee");
    check(infoWin->styleSheet().contains(ctx.theme.content.name()) &&
              infoWin->styleSheet().contains(ctx.theme.border.name()) &&
              infoWin->styleSheet().contains(ctx.theme.text.name()) &&
              infoWin->styleSheet().contains(ctx.theme.muted.name()) &&
              !infoWin->styleSheet().contains(QStringLiteral("#1e1f22")),
          "fenetre Information video aux couleurs du theme actif");
    QPointer<QWidget> infoGuard(infoWin);
    infoWin->close();
    QCoreApplication::processEvents();
    QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
    check(infoGuard.isNull() || !infoGuard->isVisible(), "fenetre Information video fermee");
    return true;
}

bool testViewerContextMenu(ViewerTestContext& ctx) {
    // Menu contextuel classique (QMenu natif, style TeamSpeak) du viewer.
    g_commands.clear();
    g_payloads.clear();
    QContextMenuEvent ce(QContextMenuEvent::Mouse, QPoint(20, 20), ctx.video->mapToGlobal(QPoint(20, 20)));
    QApplication::sendEvent(ctx.video, &ce);
    QCoreApplication::processEvents();
    QWidget* menu = ctx.video->findChild<QWidget*>(QStringLiteral("relaiViewerContextMenu"));
    check(menu && menu->isVisible(), "menu contextuel viewer visible au clic droit");
    if (!menu)
        return false;
    check(qobject_cast<QMenu*>(menu) != nullptr && menu->styleSheet().isEmpty(),
          "menu classique QMenu natif sans style personnalise");
    auto* menuStop = menu->findChild<QAction*>(QStringLiteral("relaiViewerMenuStop"));
    auto* menuVolume = menu->findChild<QSlider*>(QStringLiteral("relaiViewerMenuVolume"));
    auto* menuMute = menu->findChild<QAction*>(QStringLiteral("relaiViewerMenuMute"));
    check(menuStop && menuStop->text() == QString::fromUtf8("Arrêter de regarder le stream") && menuVolume &&
              menuMute && menuMute->isCheckable(),
          "entrees du menu viewer presentes");
    if (!menuStop || !menuVolume || !menuMute)
        return false;
    check(menuVolume->value() == 80 && !menuMute->isChecked(), "etat initial menu : volume 80, non muet");

    menuVolume->setValue(35);
    QEventLoop waitVolume;
    QTimer::singleShot(280, &waitVolume, &QEventLoop::quit);
    waitVolume.exec();
    bool sentVolume = g_commands.contains(QStringLiteral("set_volume")) && !g_payloads.isEmpty() &&
                      g_payloads.last().value(QStringLiteral("volume")).toInt() == 35;
    check(sentVolume, "slider volume envoie set_volume 35");

    menuMute->trigger();
    QCoreApplication::processEvents();
    bool sentMuted = g_commands.contains(QStringLiteral("set_sound")) &&
                     g_payloads.last().value(QStringLiteral("on")).toBool() == false;
    check(sentMuted && menuMute->isChecked(), "toggle muet envoie set_sound off");
    ctx.state[QStringLiteral("audioMuted")] = true;
    ctx.state[QStringLiteral("volume")] = 35;
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    check(menuMute->isChecked() && menuVolume->value() == 35, "menu synchronise avec l'etat (muet + volume)");

    QPointer<QWidget> menuGuard(menu);
    menuStop->trigger();
    QCoreApplication::processEvents();
    QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
    check(g_commands.contains(QStringLiteral("leave")), "Arreter de regarder envoie leave");
    check(menuGuard.isNull() || !menuGuard->isVisible(), "menu contextuel ferme apres arret");
    check(ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiVideoWidget")) == nullptr,
          "onglet viewer ferme apres arret");
    return true;
}

void testDoubleClickVideo(ViewerTestContext& ctx) {
    // Double-clic sur la video : bascule plein ecran.
    ctx.state[QStringLiteral("publishActive")] = false;
    ctx.state[QStringLiteral("viewingId")] = QString();
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    ctx.state[QStringLiteral("viewingId")] = QStringLiteral("s1");
    ctx.state[QStringLiteral("viewName")] = QStringLiteral("Flux test");
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    QWidget* video2 = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiVideoWidget"));
    check(video2 != nullptr, "video recreee pour double-clic");
    if (video2) {
        QMouseEvent dbl(QEvent::MouseButtonDblClick, QPointF(10, 10), Qt::LeftButton, Qt::LeftButton, Qt::NoModifier);
        QApplication::sendEvent(video2, &dbl);
        QCoreApplication::processEvents();
        QPointer<QWidget> ov = ctx.host.findChild<QWidget*>(QStringLiteral("relaiViewerOverlay"));
        check(ov != nullptr && ov->isVisible(), "double-clic video entre en plein ecran");
        QMouseEvent dbl2(QEvent::MouseButtonDblClick, QPointF(10, 10), Qt::LeftButton, Qt::LeftButton, Qt::NoModifier);
        QApplication::sendEvent(video2, &dbl2);
        QCoreApplication::processEvents();
        QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
        check(ov.isNull() || !ov->isVisible(), "double-clic video quitte le plein ecran");
    }
}

void testLongTitleTruncation(ViewerTestContext& ctx) {
    // Titre tronque a 40 caracteres du titre du stream.
    QString longName(50, QChar('x'));
    ctx.state[QStringLiteral("streams")] = QJsonArray{
        QJsonObject{{QStringLiteral("id"), QStringLiteral("s1")},
                    {QStringLiteral("label"), longName + QStringLiteral(" - streamer1")},
                    {QStringLiteral("name"), longName},
                    {QStringLiteral("streamer"), QStringLiteral("streamer1")}},
    };
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    auto* tb = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    check(tb && tb->tabText(1) == QStringLiteral("streamer1: ") + longName.left(40),
          "titre stream tronque a 40 caracteres");
    auto* list = ctx.page->page()->findChild<QListWidget*>(QStringLiteral("relaiStreamList"));
    check(list && list->count() == 1 && list->item(0)->text() == QStringLiteral("streamer1: ") + longName.left(40),
          "titre dans la liste des streams tronque a 40 caracteres comme l'onglet");
}

void testListDoubleClickAndAutoClose(ViewerTestContext& ctx) {
    // Double-clic dans la liste : regarde le stream et passe en plein ecran.
    ctx.state[QStringLiteral("viewingId")] = QString();
    ctx.state[QStringLiteral("streams")] = QJsonArray{
        QJsonObject{{QStringLiteral("id"), QStringLiteral("s2")},
                    {QStringLiteral("label"), QStringLiteral("Autre flux - bob")},
                    {QStringLiteral("name"), QStringLiteral("Autre flux")},
                    {QStringLiteral("streamer"), QStringLiteral("bob")}},
    };
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    auto* streamList = ctx.page->page()->findChild<QListWidget*>(QStringLiteral("relaiStreamList"));
    auto* tb2 = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    check(tb2 && tb2->count() == 1, "onglet du flux termine ferme automatiquement");
    if (streamList && streamList->count() > 0) {
        streamList->setCurrentRow(0);
        const QRect ir = streamList->visualItemRect(streamList->item(0));
        const QPoint pos = ir.center();
        QMouseEvent press(QEvent::MouseButtonPress, QPointF(pos), Qt::LeftButton, Qt::LeftButton, Qt::NoModifier);
        QMouseEvent dbl(QEvent::MouseButtonDblClick, QPointF(pos), Qt::LeftButton, Qt::LeftButton, Qt::NoModifier);
        QApplication::sendEvent(streamList->viewport(), &press);
        QApplication::sendEvent(streamList->viewport(), &dbl);
        QCoreApplication::processEvents();
        QWidget* ov = ctx.host.findChild<QWidget*>(QStringLiteral("relaiViewerOverlay"));
        check(tb2 && tb2->count() == 2 && tb2->tabText(1) == QStringLiteral("bob: Autre flux"),
              "double-clic liste cree l'onglet du flux");
        check(ov != nullptr && ov->isVisible(), "double-clic liste ouvre le plein ecran");
        if (ov) {
            auto* exitB = ctx.host.findChild<QPushButton*>(QStringLiteral("relaiViewerExitFullscreen"));
            if (exitB)
                exitB->click();
            QCoreApplication::processEvents();
            QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
        }
    }

    // Fermeture automatique de l'onglet quand le stream se termine.
    ctx.state[QStringLiteral("viewingId")] = QString();
    ctx.state[QStringLiteral("streams")] = QJsonArray();
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    QCoreApplication::sendPostedEvents(nullptr, QEvent::DeferredDelete);
    auto* tb3 = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    check(tb3 && tb3->count() == 1 &&
              ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiVideoWidget")) == nullptr,
          "onglet stream ferme automatiquement a la fin du stream");
}

void testMyStreamLayout(ViewerTestContext& ctx) {
    // Onglet "Parametres de mon stream" tant que la publication est active.
    ctx.state[QStringLiteral("publishActive")] = true;
    ctx.state[QStringLiteral("publishPaused")] = false;
    ctx.state[QStringLiteral("publishStartedAt")] = static_cast<double>(ctx.streamStartMs);
    ctx.state[QStringLiteral("publishStatus")] = QStringLiteral("En direct");
    ctx.state[QStringLiteral("publishName")] = QStringLiteral("Mon stream");
    ctx.state[QStringLiteral("publishAccessibility")] = 1;
    ctx.state[QStringLiteral("publishViewerLimit")] = 5;
    ctx.state[QStringLiteral("publishBitrate")] = 3000000;
    ctx.state[QStringLiteral("publishFps")] = 30;
    ctx.state[QStringLiteral("publishResolution")] = QStringLiteral("1080p");
    ctx.state[QStringLiteral("publishCodec")] = QStringLiteral("h264");
    ctx.state[QStringLiteral("publishAudio")] = true;
    ctx.state[QStringLiteral("publishDebug")] = true;
    ctx.state[QStringLiteral("publishViewers")] = QJsonArray{QStringLiteral("alice")};
    ctx.state[QStringLiteral("requests")] = QJsonArray{
        QJsonObject{{QStringLiteral("id"), QStringLiteral("r1")},
                    {QStringLiteral("label"), QStringLiteral("bob demande a voir")}},
    };
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    {
        QJsonObject hostileStatus = ctx.state;
        hostileStatus[QStringLiteral("publishStatus")] = QStringLiteral("Echec : <b>html_status</b>");
        updateStreamPage(ctx.page, hostileStatus);
        QCoreApplication::processEvents();
        int statusLabels = 0;
        bool allPlain = true;
        for (QLabel* label : ctx.page->page()->findChildren<QLabel*>()) {
            if (!label || !label->text().contains(QStringLiteral("html_status")))
                continue;
            ++statusLabels;
            if (label->textFormat() != Qt::PlainText)
                allPlain = false;
        }
        check(statusLabels >= 2 && allPlain, "statuts de publication distants : QLabel en texte brut (pas de HTML)");
        updateStreamPage(ctx.page, ctx.state);
        QCoreApplication::processEvents();
    }
    auto* tb2 = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    check(tb2 && tb2->count() == 2 && tb2->tabText(0) == QStringLiteral("Liste des streams") &&
              tb2->tabText(1) == QStringLiteral("Paramètres de mon stream"),
          "onglet Parametres de mon stream en deuxieme position");
    QWidget* myPage = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiMyStreamPage"));
    auto* stack = ctx.page->page()->findChild<QStackedWidget*>(QStringLiteral("relaiStreamStack"));
    check(tb2 && tb2->currentIndex() == 1 && stack && myPage && stack->currentWidget() == myPage,
          "page Parametres de mon stream affichee au lancement du stream");
    tb2->setCurrentIndex(0);
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    check(tb2->currentIndex() == 0, "l'onglet Parametres de mon stream ne reprend pas le focus aux mises a jour");
    tb2->setCurrentIndex(1);
    auto* nameEdit = ctx.page->page()->findChild<QLineEdit*>(QStringLiteral("relaiMyStreamName"));
    auto* limitSpin = ctx.page->page()->findChild<QSpinBox*>(QStringLiteral("relaiMyStreamViewerLimit"));
    auto* bitrateSpin = ctx.page->page()->findChild<QSpinBox*>(QStringLiteral("relaiMyStreamBitrate"));
    auto* myFps = ctx.page->page()->findChild<QComboBox*>(QStringLiteral("relaiMyStreamFps"));
    auto* myResolution = ctx.page->page()->findChild<QComboBox*>(QStringLiteral("relaiMyStreamResolution"));
    auto* waiting = ctx.page->page()->findChild<QListWidget*>(QStringLiteral("relaiMyStreamWaiting"));
    auto* viewers = ctx.page->page()->findChild<QListWidget*>(QStringLiteral("relaiMyStreamViewers"));
    auto* debugChk = ctx.page->page()->findChild<QCheckBox*>(QStringLiteral("relaiMyStreamDebug"));
    check(myPage && nameEdit && nameEdit->text() == QStringLiteral("Mon stream") && limitSpin &&
              limitSpin->value() == 5 && bitrateSpin && bitrateSpin->value() == 3000 && debugChk &&
              debugChk->isChecked() && debugChk->text() == QStringLiteral("Logging"),
          "parametres du stream affiches dans l'onglet");
    check(myFps && myFps->currentData().toInt() == 30 && myFps->findData(60) >= 0 && myFps->findData(90) < 0 &&
              myFps->findData(120) < 0,
          "FPS du stream H264 plafonne a 60");
    check(myResolution && myResolution->currentData().toString() == QStringLiteral("1080p") &&
              myResolution->findData(QStringLiteral("1440p")) >= 0 &&
              myResolution->findData(QStringLiteral("2160p")) >= 0,
          "resolutions 1440p et 2160p proposees dans les parametres");
    if (waiting && viewers) {
        check(waiting->count() == 1 && viewers->count() == 1 && viewers->item(0)->text() == QStringLiteral("alice"),
              "spectateurs et liste d'attente affiches");
    }
}

void testMyStreamStatsAndLogs(ViewerTestContext& ctx, const QString& dataDir) {
    auto* myTabs = ctx.page->page()->findChild<QTabWidget*>(QStringLiteral("relaiMyStreamTabs"));
    auto* debugLog = ctx.page->page()->findChild<QPlainTextEdit*>(QStringLiteral("relaiMyStreamDebugLog"));
    auto* statsPage = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiStreamStatsPage"));
    auto* fpsChart = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiStatsFpsChart"));
    auto* dropChart = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiStatsDropChart"));
    auto* bitrateChart = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiStatsBitrateChart"));
    auto* frameTimeChart = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiStatsFrameTimeChart"));
    auto* readout = ctx.page->page()->findChild<QLabel*>(QStringLiteral("relaiStatsReadout"));
    check(myTabs && myTabs->count() == 3 && myTabs->tabText(1) == QStringLiteral("Statistiques") &&
              myTabs->tabText(2) == QStringLiteral("Logs") && debugLog,
          "onglets Statistiques et Logs dans Parametres de mon stream");
    check(statsPage && fpsChart && dropChart && bitrateChart && frameTimeChart &&
              fpsChart->property("sampleCount").toInt() == 2 && dropChart->property("sampleCount").toInt() == 2 &&
              bitrateChart->property("sampleCount").toInt() == 2 &&
              frameTimeChart->property("sampleCount").toInt() == 2 && readout &&
              readout->text().contains(QStringLiteral("60")) && readout->text().contains(QStringLiteral("16.9")) &&
              readout->text().contains(QStringLiteral("capturées/s")) &&
              readout->text().contains(QStringLiteral("encodées/s")) &&
              readout->text().contains(QStringLiteral("envoyées/s")),
          "graphiques de statistiques alimentes");
    check(!ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiStatsViewersChart")) &&
              !ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiStatsAudioChart")),
          "graphiques Affluence et Audio visionnage retires");
    check(debugLog && debugLog->isReadOnly() && debugLog->toPlainText().contains(QStringLiteral("captured_1s=60")),
          "journal du plugin affiche dans l'onglet Logs");
    check(debugLog && !debugLog->toPlainText().contains(QStringLiteral("avant lancement")) &&
              !debugLog->toPlainText().contains(QStringLiteral("captured_1s=58")),
          "journal filtre aux lignes posterieures au lancement du stream");
    if (myTabs && debugLog) {
        QFile logFile(dataDir + QStringLiteral("/plugin.log"));
        if (logFile.open(QIODevice::Append)) {
            logFile.write("time=2026-12-26T08:00:01.500+01:00 level=INFO msg=\"stream debug\" captured_1s=59 "
                          "encoded_1s=59\n");
            logFile.close();
        }
        myTabs->setCurrentIndex(2);
        QCoreApplication::processEvents();
        check(debugLog->toPlainText().contains(QStringLiteral("captured_1s=59")),
              "journal du plugin actualise a l'ouverture de l'onglet Logs");
        if (logFile.open(QIODevice::Append)) {
            logFile.write("time=2026-12-26T08:11:37.817+01:00 level=INFO msg=rx line=notify_rx_test\n");
            logFile.write("time=2026-12-26T08:11:38.123456789+01:00 level=INFO msg=rx line=notify_rx_nano\n");
            logFile.write("time=2026-12-26T08:11:37.817+01:00 level=WARN msg=warn test\n");
            logFile.write("time=2026-12-26T08:11:37.817+01:00 level=DEBUG msg=debug test\n");
            logFile.write("time=2026-12-26T08:11:37.817+01:00 level=ERROR msg=error test\n");
            logFile.close();
        }
        myTabs->setCurrentIndex(1);
        myTabs->setCurrentIndex(2);
        QCoreApplication::processEvents();
        QString verboseText = debugLog->toPlainText();
        check(verboseText.contains(QStringLiteral("line=notify_rx_test")) &&
                  verboseText.contains(QStringLiteral("line=notify_rx_nano")) &&
                  verboseText.contains(QStringLiteral("level=WARN msg=warn test")) &&
                  verboseText.contains(QStringLiteral("level=DEBUG msg=debug test")) &&
                  verboseText.contains(QStringLiteral("level=ERROR msg=error test")),
              "Logging actif : INFO, WARN, DEBUG et ERROR affiches dans Logs");
        QJsonObject quiet = ctx.state;
        quiet[QStringLiteral("publishDebug")] = false;
        updateStreamPage(ctx.page, quiet);
        QCoreApplication::processEvents();
        myTabs->setCurrentIndex(1);
        myTabs->setCurrentIndex(2);
        QCoreApplication::processEvents();
        QString filteredText = debugLog->toPlainText();
        check(filteredText.contains(QStringLiteral("line=notify_rx_test")) &&
                  filteredText.contains(QStringLiteral("level=ERROR msg=error test")) &&
                  !filteredText.contains(QStringLiteral("level=WARN msg=warn test")) &&
                  !filteredText.contains(QStringLiteral("level=DEBUG msg=debug test")),
              "Logging inactif : seuls INFO et ERROR restent affiches dans Logs");
        QJsonObject laterStart = ctx.state;
        laterStart[QStringLiteral("publishStartedAt")] = static_cast<double>(
            QDateTime::fromString(QStringLiteral("2026-12-26T08:10:00.000+01:00"), Qt::ISODateWithMs)
                .toMSecsSinceEpoch());
        updateStreamPage(ctx.page, laterStart);
        QCoreApplication::processEvents();
        myTabs->setCurrentIndex(1);
        myTabs->setCurrentIndex(2);
        QCoreApplication::processEvents();
        const QString laterText = debugLog->toPlainText();
        check(!laterText.contains(QStringLiteral("captured_1s=60")) &&
                  laterText.contains(QStringLiteral("line=notify_rx_test")),
              "filtre Logs suit le nouvel horodatage de lancement");
        updateStreamPage(ctx.page, ctx.state);
        QCoreApplication::processEvents();
    }
}

void testMyStreamInteractions(ViewerTestContext& ctx) {
    auto* waiting = ctx.page->page()->findChild<QListWidget*>(QStringLiteral("relaiMyStreamWaiting"));
    if (waiting && waiting->count() > 0) {
        g_commands.clear();
        g_payloads.clear();
        auto* accept = ctx.page->page()->findChild<QPushButton*>(QStringLiteral("relaiMyStreamAccept"));
        if (accept)
            accept->click();
        check(g_commands.contains(QStringLiteral("accept")) && !g_payloads.isEmpty() &&
                  g_payloads.last().value(QStringLiteral("id")).toString() == QStringLiteral("r1"),
              "accepter depuis la liste d'attente");
    }
    auto* nameEdit = ctx.page->page()->findChild<QLineEdit*>(QStringLiteral("relaiMyStreamName"));
    auto* bitrateSpin = ctx.page->page()->findChild<QSpinBox*>(QStringLiteral("relaiMyStreamBitrate"));
    if (nameEdit && bitrateSpin) {
        g_commands.clear();
        g_payloads.clear();
        nameEdit->setText(QStringLiteral("Nouveau nom"));
        bitrateSpin->setValue(4500);
        QEventLoop waitApply;
        QTimer::singleShot(380, &waitApply, &QEventLoop::quit);
        waitApply.exec();
        bool found = false;
        for (int i = 0; i < g_commands.size(); ++i) {
            if (g_commands.at(i) == QStringLiteral("update_stream") &&
                g_payloads.at(i).value(QStringLiteral("bitrate")).toInt() == 4500000 &&
                g_payloads.at(i).value(QStringLiteral("resolution")).toString() == QStringLiteral("1080p") &&
                g_payloads.at(i).value(QStringLiteral("fps")).toInt() == 30 &&
                g_payloads.at(i).value(QStringLiteral("debug")).toBool() == true) {
                found = true;
            }
        }
        check(found, "modification a la volee envoie update_stream");
    }
    auto* myFps = ctx.page->page()->findChild<QComboBox*>(QStringLiteral("relaiMyStreamFps"));
    QJsonObject av1State = ctx.state;
    av1State[QStringLiteral("publishCodec")] = QStringLiteral("av1");
    av1State[QStringLiteral("publishFps")] = 120;
    updateStreamPage(ctx.page, av1State);
    QCoreApplication::processEvents();
    check(myFps && myFps->findData(90) >= 0 && myFps->findData(120) >= 0 && myFps->currentData().toInt() == 120,
          "FPS du stream AV1 autorise jusqu'a 120");
    QJsonObject h264High = av1State;
    h264High[QStringLiteral("publishCodec")] = QStringLiteral("h264");
    updateStreamPage(ctx.page, h264High);
    QCoreApplication::processEvents();
    check(myFps && myFps->findData(90) < 0 && myFps->findData(120) < 0 && myFps->currentData().toInt() == 60,
          "FPS du stream H264 ramene a 60");
    ctx.state[QStringLiteral("publishActive")] = false;
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    auto* tb2 = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    check(tb2 && tb2->count() == 1 && tb2->tabText(1) != QStringLiteral("Paramètres de mon stream"),
          "onglet Parametres de mon stream retire a la fin du partage");
}

void testCollapsibleContainers() {
    {
        ScrollPage scroll;
        auto* content = new QWidget;
        content->setMinimumHeight(700);
        scroll.setWidget(content);
        scroll.resize(320, 120);
        scroll.show();
        QCoreApplication::processEvents();
        check(scroll.minimumSizeHint() == QSize(0, 0), "ScrollPage peut etre compressee");
        check(scroll.verticalScrollBar()->maximum() > 0, "ScrollPage affiche un ascenseur quand le contenu depasse");
        scroll.hide();
    }
    {
        ActivePageStack stack;
        auto* compact = new QWidget;
        compact->setMinimumHeight(40);
        auto* tall = new QWidget;
        tall->setMinimumHeight(700);
        stack.addWidget(compact);
        stack.addWidget(tall);
        stack.setCurrentWidget(compact);
        QCoreApplication::processEvents();
        check(stack.minimumSizeHint().height() >= 40 && stack.minimumSizeHint().height() < 700,
              "ActivePageStack ignore la hauteur de la page cachee");
        stack.setCurrentWidget(tall);
        QCoreApplication::processEvents();
        check(stack.minimumSizeHint().height() >= 700, "ActivePageStack suit la page courante");
        stack.hide();
    }
    {
        QSplitter splitter(Qt::Vertical);
        auto* pane = new CollapsiblePane;
        auto* paneLayout = new QVBoxLayout(pane);
        paneLayout->setContentsMargins(0, 0, 0, 0);
        auto* scroll = new ScrollPage(pane);
        auto* content = new QWidget;
        content->setMinimumHeight(700);
        scroll->setWidget(content);
        paneLayout->addWidget(scroll);
        auto* chat = new QWidget;
        splitter.addWidget(pane);
        splitter.addWidget(chat);
        splitter.resize(600, 700);
        splitter.show();
        QCoreApplication::processEvents();
        splitter.setSizes(QList<int>{60, 640});
        QCoreApplication::processEvents();
        check(pane->minimumSizeHint() == QSize(0, 0) && pane->sizePolicy().verticalPolicy() == QSizePolicy::Expanding,
              "CollapsiblePane ne fixe aucun plancher de taille");
        check(pane->height() <= 90 && chat->height() >= 580, "le splitter reduit le panneau et agrandit le chat");
        splitter.hide();
    }
}

void testScrollableStreamPages() {
    ViewerTestContext ctx;
    initViewerPage(ctx, 0);
    auto* stack = ctx.page->page()->findChild<QStackedWidget*>(QStringLiteral("relaiStreamStack"));
    auto* tabs = ctx.page->page()->findChild<QTabBar*>(QStringLiteral("relaiStreamTabBar"));
    check(dynamic_cast<ActivePageStack*>(stack) != nullptr, "la page Stream utilise ActivePageStack");
    auto* playerScroll = stack ? dynamic_cast<ScrollPage*>(stack->currentWidget()) : nullptr;
    check(playerScroll != nullptr, "la page lecteur est defilable");
    if (playerScroll) {
        ctx.host.resize(800, 190);
        ctx.page->page()->setGeometry(ctx.host.rect());
        QCoreApplication::processEvents();
        check(playerScroll->verticalScrollBar()->maximum() > 0,
              "le lecteur defile quand la page est compressee");
    }
    if (tabs) {
        tabs->setCurrentIndex(0);
        QCoreApplication::processEvents();
    }
    auto* listScroll = stack ? dynamic_cast<ScrollPage*>(stack->currentWidget()) : nullptr;
    check(listScroll != nullptr, "la page liste des streams est defilable");
    if (listScroll) {
        check(listScroll->verticalScrollBar()->maximum() > 0,
              "la liste des streams defile quand la page est compressee");
    }
    ctx.host.resize(1000, 700);
    ctx.page->page()->setGeometry(ctx.host.rect());
    QCoreApplication::processEvents();
    ctx.state[QStringLiteral("publishActive")] = true;
    ctx.state[QStringLiteral("publishStatus")] = QStringLiteral("En direct");
    updateStreamPage(ctx.page, ctx.state);
    QCoreApplication::processEvents();
    auto* myPage = ctx.page->page()->findChild<QWidget*>(QStringLiteral("relaiMyStreamPage"));
    auto* myTabs = ctx.page->page()->findChild<QTabWidget*>(QStringLiteral("relaiMyStreamTabs"));
    auto* myScroll = dynamic_cast<ScrollPage*>(myPage);
    auto* settingsScroll = myTabs ? dynamic_cast<ScrollPage*>(myTabs->widget(0)) : nullptr;
    check(myScroll != nullptr && stack && stack->currentWidget() == myPage,
          "la page Parametres de mon stream reste active et defilable");
    check(settingsScroll != nullptr, "l'onglet Reglages est defilable");
    if (settingsScroll) {
        ctx.host.resize(800, 190);
        ctx.page->page()->setGeometry(ctx.host.rect());
        QCoreApplication::processEvents();
        check(settingsScroll->verticalScrollBar()->maximum() > 0,
              "l'onglet Reglages defile quand la page est compressee");
    }
}

} // namespace

int main(int argc, char** argv) {
    qputenv("QT_QPA_PLATFORM", "offscreen");
    QApplication app(argc, argv);
    i18n::setPreference(QStringLiteral("fr"));
    testStreamTabLabels();
    testCollapsibleContainers();

    QTemporaryDir testDataDir;
    g_testDataDir = testDataDir.path();
    const qint64 streamStartMs =
        QDateTime::fromString(QStringLiteral("2026-12-26T08:00:00.000+01:00"), Qt::ISODateWithMs).toMSecsSinceEpoch();
    {
        QFile logFile(g_testDataDir + QStringLiteral("/plugin.log"));
        if (logFile.open(QIODevice::WriteOnly)) {
            logFile.write("time=2026-12-26T07:59:59.999+01:00 level=INFO msg=\"avant lancement\"\n");
            logFile.write("time=2026-12-26T08:00:00.000+01:00 level=INFO msg=\"stream debug\" captured_1s=60 "
                          "encoded_1s=60\n");
            logFile.write("stream debug captured_1s=58 sans horodatage\n");
            logFile.close();
        }
    }

    ViewerTestContext ctx;
    initViewerPage(ctx, streamStartMs);
    testInitialTabsAndTitle(ctx);
    testFrameGuardAndRenderer();
    if (!testVideoAndFullscreen(ctx))
        return 1;
    if (!testPublishHeaderControls(ctx))
        return 1;
    testPlayerErrorMessage(ctx);
    if (!testVideoInfoWindow(ctx))
        return 1;
    if (!testViewerContextMenu(ctx))
        return 1;
    testDoubleClickVideo(ctx);
    testLongTitleTruncation(ctx);
    testListDoubleClickAndAutoClose(ctx);
    testMyStreamLayout(ctx);
    testMyStreamStatsAndLogs(ctx, g_testDataDir);
    testMyStreamInteractions(ctx);
    testScrollableStreamPages();

    std::printf("RESULT failures=%d\n", failures);
    return failures ? 1 : 0;
}
