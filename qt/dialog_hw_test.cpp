// Test headless (QPA offscreen) de la verification materielle par codec dans
// le dialogue Qt de partage : compile avec qt/dialogs.cpp, sans TS3.
#include "i18n.h"
#include "qt_shared.h"
#include "source_tiles.h"

#include <QApplication>
#include <QCheckBox>
#include <QComboBox>
#include <QDialog>
#include <QJsonArray>
#include <QJsonObject>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QListView>
#include <QPushButton>
#include <QSlider>
#include <QSpinBox>
#include <QStackedWidget>
#include <QTabWidget>
#include <QTimer>

#include <cstdio>

QString qtCommand(const QString& cmd, const QJsonObject&) {
    if (cmd == QLatin1String("hardware_codecs")) {
        return QStringLiteral("{\"hardwareCodecs\":{\"h264\":\"h264_nvenc\",\"av1\":\"\","
                              "\"vp9\":\"\",\"vp8\":\"\"},\"hardwarePending\":false}");
    }
    return QStringLiteral("{}");
}
QString qtDataDir() {
    return QString();
}
void qtLog(const QString&) {}
bool qtDebugMarker(const QString&) {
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
}

QDialog* findTopDialog(const QString& title = QString()) {
    for (QWidget* w : QApplication::topLevelWidgets()) {
        auto* d = qobject_cast<QDialog*>(w);
        if (!d)
            continue;
        if (title.isEmpty() || d->windowTitle() == title)
            return d;
    }
    return nullptr;
}

void testSourceTileMode() {
    SourceListWidget probe(QStringLiteral("window"));
    probe.resize(660, 420);
    probe.show();
    for (int i = 0; i < 6; ++i) {
        probe.addSourceItem(QStringLiteral("Fenetre %1").arg(i), QStringLiteral("window"),
                            QVariantMap{{QStringLiteral("kind"), QStringLiteral("window")}}, QRect(),
                            QStringLiteral("Fenetre %1").arg(i));
    }
    probe.setTileMode(true);
    QCoreApplication::processEvents();
    QCoreApplication::processEvents();
    const QRect r0 = probe.visualItemRect(probe.item(0));
    const QRect r1 = probe.visualItemRect(probe.item(1));
    const QRect r2 = probe.visualItemRect(probe.item(2));
    const QRect r3 = probe.visualItemRect(probe.item(3));
    const QRect r4 = probe.visualItemRect(probe.item(4));
    check(r0.y() == r1.y() && r1.y() == r2.y() && r0.x() < r1.x() && r1.x() < r2.x(),
          "mode tuiles : 3 colonnes par ligne");
    check(r3.y() > r0.y() && r3.x() == r0.x() && r4.x() > r3.x(), "mode tuiles : retour a la ligne apres 3");
    check(probe.iconSize().width() > 0 && probe.gridSize().height() > probe.iconSize().height(),
          "mode tuiles : vignettes dimensionnees");
}

QJsonObject buildShareSources() {
    QJsonObject sources;
    QJsonObject monitor;
    monitor[QStringLiteral("label")] = QStringLiteral("Ecran 1 (principal) - 1920x1080");
    monitor[QStringLiteral("source")] =
        QJsonObject{{QStringLiteral("kind"), QStringLiteral("monitor")}, {QStringLiteral("index"), 0}};
    sources[QStringLiteral("monitors")] = QJsonArray{monitor};
    sources[QStringLiteral("windows")] = QJsonArray{QStringLiteral("Bloc-notes"), QStringLiteral("Navigateur")};
    sources[QStringLiteral("audioApps")] = QJsonArray();
    sources[QStringLiteral("hardwareCodecs")] = QJsonObject{
        {QStringLiteral("h264"), QStringLiteral("h264_nvenc")},
        {QStringLiteral("av1"), QString()},
        {QStringLiteral("vp9"), QString()},
        {QStringLiteral("vp8"), QString()},
    };
    sources[QStringLiteral("hardwarePending")] = false;
    return sources;
}

bool runShareSourcesTest(QApplication& app, const QJsonObject& sources) {
    QTimer::singleShot(50, [&]() {
        QDialog* dlg = findTopDialog();
        if (!dlg) {
            check(false, "dialogue partage trouve");
            app.exit(1);
            return;
        }
        QComboBox* codec = nullptr;
        for (QComboBox* c : dlg->findChildren<QComboBox*>()) {
            if (c->count() == 4 && c->itemText(0) == QLatin1String("VP8") && c->itemText(3) == QLatin1String("H264")) {
                codec = c;
                break;
            }
        }
        QCheckBox* hw = nullptr;
        for (QCheckBox* c : dlg->findChildren<QCheckBox*>()) {
            if (c->text() == QLatin1String("Encodage materiel (GPU)")) {
                hw = c;
                break;
            }
        }
        if (!codec || !hw) {
            check(false, "controles codec et materiel trouves");
            app.exit(1);
            return;
        }
        QComboBox* fps = nullptr;
        for (QComboBox* c : dlg->findChildren<QComboBox*>()) {
            if (c->findData(90) >= 0 && c->findData(120) >= 0) {
                fps = c;
                break;
            }
        }
        check(fps != nullptr && fps->findData(60) >= 0, "VP8 : options FPS 90 et 120 presentes");
        auto* resolution = dlg->findChild<QComboBox*>(QStringLiteral("relaiShareResolution"));
        check(resolution && resolution->findData(QStringLiteral("1440p")) >= 0 &&
                  resolution->findData(QStringLiteral("2160p")) >= 0,
              "resolutions 1440p et 2160p proposees dans le dialogue");
        check(!dlg->findChild<QComboBox*>(QStringLiteral("relaiSharePreset")), "selecteur prereglage absent");
        check(!hw->isEnabled() && !hw->isChecked(), "VP8 sans materiel : case desactivee et decochee");
        if (fps)
            fps->setCurrentIndex(fps->findData(120));
        codec->setCurrentIndex(3);
        check(hw->isEnabled() && hw->toolTip().contains(QStringLiteral("h264_nvenc")),
              "H264 verifie : case active et encodeur en infobulle");
        check(fps && fps->findData(120) < 0 && fps->findData(90) < 0 && fps->findData(60) >= 0 &&
                  fps->currentData().toInt() == 60,
              "H264 : FPS plafonne a 60 et 120 ramene a 60");
        hw->setChecked(true);
        codec->setCurrentIndex(2);
        check(!hw->isEnabled() && !hw->isChecked(), "AV1 non verifie : case desactivee et decochee");
        check(fps && fps->findData(90) >= 0 && fps->findData(120) >= 0, "AV1 : options FPS 90 et 120 presentes");
        codec->setCurrentIndex(3);
        check(hw->isEnabled(), "retour H264 : case reactivee");
        check(fps && fps->findData(120) < 0 && fps->findData(60) >= 0, "retour H264 : FPS replafonne a 60");

        auto* tabs = dlg->findChild<QTabWidget*>(QStringLiteral("relaiSourceTabs"));
        auto* screens = dlg->findChild<QListWidget*>(QStringLiteral("relaiSourceScreens"));
        auto* windows = dlg->findChild<QListWidget*>(QStringLiteral("relaiSourceWindows"));
        auto* cameras = dlg->findChild<QListWidget*>(QStringLiteral("relaiSourceCameras"));
        if (!tabs || !screens || !windows || !cameras) {
            check(false, "selecteur de sources trouve");
            app.exit(1);
            return;
        }
        check(tabs->count() == 3 && tabs->tabText(0) == QString::fromUtf8("Écrans") &&
                  tabs->tabText(1) == QString::fromUtf8("Fenêtres") && tabs->tabText(2) == QString::fromUtf8("Caméra"),
              "onglets source Ecrans / Fenetres / Camera");
        check(screens->count() == 2 &&
                  screens->item(0)->text() == QStringLiteral("Ecran entier (tous les moniteurs)") &&
                  screens->item(1)->text().startsWith(QStringLiteral("Ecran 1")),
              "onglet Ecrans : ecran entier + moniteurs");
        check(windows->count() == 2 && windows->item(0)->text() == QStringLiteral("Fenetre : Bloc-notes") &&
                  windows->item(1)->text() == QStringLiteral("Fenetre : Navigateur"),
              "onglet Fenetres : fenetres enumerees");
        check(cameras->count() == 1 && !(cameras->item(0)->flags() & Qt::ItemIsSelectable),
              "onglet Camera : placeholder non selectionnable");
        auto* viewMode = dlg->findChild<QComboBox*>(QStringLiteral("relaiSourceViewMode"));
        check(viewMode && viewMode->findData(QStringLiteral("list")) >= 0 &&
                  viewMode->findData(QStringLiteral("tiles")) >= 0,
              "selecteur de mode d'affichage Liste / Tuiles present");
        if (viewMode) {
            check(viewMode->currentData().toString() == QStringLiteral("tiles") &&
                      screens->viewMode() == QListView::IconMode && windows->viewMode() == QListView::IconMode &&
                      cameras->viewMode() == QListView::IconMode,
                  "mode tuiles par defaut applique aux 3 onglets");
            check(!screens->item(0)->icon().isNull() && !windows->item(0)->icon().isNull() &&
                      !windows->item(1)->icon().isNull() && !cameras->item(0)->icon().isNull() &&
                      screens->iconSize().width() > 0 && windows->iconSize().height() > 0,
                  "vignettes de previsualisation presentes par defaut");
            viewMode->setCurrentIndex(viewMode->findData(QStringLiteral("list")));
            QCoreApplication::processEvents();
            check(screens->viewMode() == QListView::ListMode && windows->viewMode() == QListView::ListMode &&
                      windows->item(0)->icon().isNull(),
                  "bascule en mode liste sans vignettes");
            viewMode->setCurrentIndex(viewMode->findData(QStringLiteral("tiles")));
            QCoreApplication::processEvents();
            check(screens->viewMode() == QListView::IconMode && windows->viewMode() == QListView::IconMode &&
                      !windows->item(0)->icon().isNull(),
                  "retour en mode tuiles");
        }
        tabs->setCurrentWidget(windows);
        windows->setCurrentRow(1);
        QPushButton* nextBtn = nullptr;
        QPushButton* closeBtn = nullptr;
        QPushButton* cancelBtn = nullptr;
        QPushButton* launchBtn = nullptr;
        for (QPushButton* b : dlg->findChildren<QPushButton*>()) {
            if (b->text() == QStringLiteral("Suivant"))
                nextBtn = b;
            else if (b->text() == QStringLiteral("Fermer"))
                closeBtn = b;
            else if (b->text() == QStringLiteral("Annuler"))
                cancelBtn = b;
            else if (b->text() == QStringLiteral("Lancer le stream"))
                launchBtn = b;
        }
        check(nextBtn && closeBtn && cancelBtn && launchBtn, "boutons des 2 etapes presents");
        auto* stack = dlg->findChild<QStackedWidget*>(QStringLiteral("relaiShareStack"));
        check(stack && stack->count() == 2 && stack->currentIndex() == 0, "etape 1 source affichee au depart");
        if (nextBtn)
            nextBtn->click();
        check(stack && stack->currentIndex() == 1, "Suivant ouvre l'etape 2 reglages");
        if (launchBtn)
            launchBtn->click();
    });

    QJsonObject out;
    const bool accepted = runShareDialog(nullptr, QJsonObject(), sources, &out);
    check(accepted, "dialogue accepte apres partage");
    check(out.value(QStringLiteral("source")).toObject().value(QStringLiteral("kind")).toString() ==
                  QStringLiteral("window") &&
              out.value(QStringLiteral("source")).toObject().value(QStringLiteral("title")).toString() ==
                  QStringLiteral("Navigateur"),
          "source fenetre selectionnee transmise");
    return accepted;
}

bool runShareRestoreTest(QApplication& app, const QJsonObject& sources) {
    // Derniers reglages utilises : les inputs sont pre-remplis a l'ouverture.
    QJsonObject last{
        {QStringLiteral("name"), QStringLiteral("Mon direct")},
        {QStringLiteral("resolution"), QStringLiteral("480p")},
        {QStringLiteral("fps"), 90},
        {QStringLiteral("videoCodec"), QStringLiteral("h264")},
        {QStringLiteral("hardware"), true},
        {QStringLiteral("bitrate"), 4500000},
        {QStringLiteral("audioBitrateKbps"), 192},
        {QStringLiteral("accessibility"), 2},
        {QStringLiteral("viewerLimit"), 7},
        {QStringLiteral("audio"), true},
        {QStringLiteral("audioMode"), QStringLiteral("selected")},
        {QStringLiteral("masterVolume"), 65},
        {QStringLiteral("hideCursor"), true},
        {QStringLiteral("debug"), true},
    };
    QJsonObject restoreState{{QStringLiteral("lastStream"), last}};
    QJsonObject restoredOut;
    QTimer::singleShot(50, [&]() {
        QDialog* dlg = findTopDialog();
        if (!dlg) {
            check(false, "dialogue partage restauration trouve");
            app.exit(1);
            return;
        }
        auto* name = dlg->findChild<QLineEdit*>(QStringLiteral("relaiShareName"));
        auto* cursor = dlg->findChild<QCheckBox*>(QStringLiteral("relaiShareCursor"));
        auto* resolution = dlg->findChild<QComboBox*>(QStringLiteral("relaiShareResolution"));
        auto* fps = dlg->findChild<QComboBox*>(QStringLiteral("relaiShareFps"));
        auto* codec = dlg->findChild<QComboBox*>(QStringLiteral("relaiShareCodec"));
        auto* hardware = dlg->findChild<QCheckBox*>(QStringLiteral("relaiShareHardware"));
        auto* bitrate = dlg->findChild<QSpinBox*>(QStringLiteral("relaiShareBitrate"));
        auto* audioBitrate = dlg->findChild<QComboBox*>(QStringLiteral("relaiShareAudioBitrate"));
        auto* privacy = dlg->findChild<QComboBox*>(QStringLiteral("relaiSharePrivacy"));
        auto* limit = dlg->findChild<QSpinBox*>(QStringLiteral("relaiShareViewerLimit"));
        auto* audio = dlg->findChild<QCheckBox*>(QStringLiteral("relaiShareAudio"));
        auto* audioMode = dlg->findChild<QComboBox*>(QStringLiteral("relaiShareAudioMode"));
        auto* master = dlg->findChild<QSlider*>(QStringLiteral("relaiShareMasterVolume"));
        auto* debug = dlg->findChild<QCheckBox*>(QStringLiteral("relaiShareDebug"));
        const bool controls = name && cursor && resolution && fps && codec && hardware && bitrate && audioBitrate &&
                              privacy && limit && audio && audioMode && master && debug;
        check(controls, "controles de partage identifies");
        if (controls) {
            check(name->text() == QStringLiteral("Mon direct"), "nom restaure");
            check(!cursor->isChecked(), "affichage curseur restaure");
            check(resolution->currentData().toString() == QStringLiteral("480p"), "resolution restauree");
            check(fps->currentData().toInt() == 60, "fps h264 restaure plafonne a 60");
            check(codec->currentData().toString() == QStringLiteral("h264"), "codec restaure");
            check(fps->findData(90) < 0 && fps->findData(120) < 0, "fps h264 restaure sans 90 ni 120");
            check(hardware->isEnabled() && hardware->isChecked(), "encodage materiel restaure");
            check(bitrate->value() == 4500, "debit video restaure");
            check(audioBitrate->currentData().toInt() == 192, "debit audio restaure");
            check(privacy->currentData().toInt() == 2, "confidentialite restauree");
            check(limit->value() == 7, "limite spectateurs restauree");
            check(audio->isChecked(), "partage audio restaure");
            check(audioMode->currentIndex() == 1, "mode audio restaure");
            check(master->value() == 65, "volume principal restaure");
            check(debug->isChecked(), "option debug restauree");
        }
        QPushButton* launchBtn = dlg->findChild<QPushButton*>(QStringLiteral("relaiShareLaunch"));
        QPushButton* nextBtn = dlg->findChild<QPushButton*>(QStringLiteral("relaiShareNext"));
        auto* stack = dlg->findChild<QStackedWidget*>(QStringLiteral("relaiShareStack"));
        check(stack && stack->currentIndex() == 0 && nextBtn && launchBtn, "etape 1 restauration prete");
        if (nextBtn)
            nextBtn->click();
        check(stack && stack->currentIndex() == 1, "etape 2 reglages ouverte apres Suivant");
        QCoreApplication::processEvents();
        if (controls && stack && launchBtn) {
            QLabel* videoSection = nullptr;
            QLabel* audioSection = nullptr;
            QLabel* audioBitrateText = nullptr;
            QLabel* debugSection = nullptr;
            for (QLabel* l : dlg->findChildren<QLabel*>()) {
                if (l->text() == QStringLiteral("Vidéo"))
                    videoSection = l;
                else if (l->text() == QStringLiteral("Audio"))
                    audioSection = l;
                else if (l->text() == QStringLiteral("Débit audio (Kbps)"))
                    audioBitrateText = l;
                else if (l->text() == QStringLiteral("Debug"))
                    debugSection = l;
            }
            check(videoSection && videoSection->mapTo(dlg, QPoint(0, 0)).y() < resolution->mapTo(dlg, QPoint(0, 0)).y(),
                  "label Video en tete");
            check(audioSection && audioBitrate && audioBitrateText &&
                      audioSection->mapTo(dlg, QPoint(0, 0)).y() < audioBitrate->mapTo(dlg, QPoint(0, 0)).y() &&
                      audioBitrate->mapTo(dlg, QPoint(0, 0)).y() < debug->mapTo(dlg, QPoint(0, 0)).y(),
                  "debit audio dans la section Audio");
            check(debug->mapTo(dlg, QPoint(0, 0)).y() > master->mapTo(dlg, QPoint(0, 0)).y() &&
                      debug->mapTo(dlg, QPoint(0, 0)).y() < launchBtn->mapTo(dlg, QPoint(0, 0)).y(),
                  "option debug placee tout a la fin");
            check(debugSection && debug->text() == QStringLiteral("Logging") &&
                      debugSection->mapTo(dlg, QPoint(0, 0)).y() < debug->mapTo(dlg, QPoint(0, 0)).y(),
                  "section Debug avant le toggle Logging");
        }
        if (launchBtn)
            launchBtn->click();
    });
    const bool acceptedRestore = runShareDialog(nullptr, restoreState, sources, &restoredOut);
    check(acceptedRestore, "dialogue restaure accepte");
    check(restoredOut.value(QStringLiteral("name")).toString() == QStringLiteral("Mon direct") &&
              restoredOut.value(QStringLiteral("resolution")).toString() == QStringLiteral("480p") &&
              restoredOut.value(QStringLiteral("fps")).toInt() == 60 &&
              restoredOut.value(QStringLiteral("videoCodec")).toString() == QStringLiteral("h264") &&
              restoredOut.value(QStringLiteral("hardware")).toBool() &&
              restoredOut.value(QStringLiteral("bitrate")).toInt() == 4500000 &&
              restoredOut.value(QStringLiteral("audioBitrateKbps")).toInt() == 192 &&
              restoredOut.value(QStringLiteral("accessibility")).toInt() == 2 &&
              restoredOut.value(QStringLiteral("viewerLimit")).toInt() == 7 &&
              restoredOut.value(QStringLiteral("audio")).toBool() &&
              restoredOut.value(QStringLiteral("audioMode")).toString() == QStringLiteral("selected") &&
              restoredOut.value(QStringLiteral("masterVolume")).toInt() == 65 &&
              restoredOut.value(QStringLiteral("debug")).toBool() &&
              restoredOut.value(QStringLiteral("source")).toObject().value(QStringLiteral("hideCursor")).toBool(),
          "payload partage reprend les derniers reglages");
    return acceptedRestore;
}

void runShareCameraTest(QApplication& app, const QJsonObject& sources) {
    // Onglet Camera : liste des cameras fournies par Go et source transmise.
    QJsonObject cameraSources = sources;
    cameraSources[QStringLiteral("cameras")] =
        QJsonArray{QStringLiteral("Logitech HD Webcam"), QStringLiteral("OBS Virtual Camera")};
    QJsonObject cameraOut;
    bool cameraUiOk = false;
    QTimer::singleShot(50, [&]() {
        QDialog* dlg = findTopDialog();
        if (!dlg) {
            check(false, "dialogue camera trouve");
            app.exit(1);
            return;
        }
        auto* tabs = dlg->findChild<QTabWidget*>(QStringLiteral("relaiSourceTabs"));
        auto* cameras = dlg->findChild<QListWidget*>(QStringLiteral("relaiSourceCameras"));
        if (!tabs || !cameras) {
            check(false, "selecteur camera trouve");
            app.exit(1);
            return;
        }
        tabs->setCurrentWidget(cameras);
        check(cameras->count() == 2 && cameras->item(0)->text() == QStringLiteral("Logitech HD Webcam") &&
                  cameras->item(1)->text() == QStringLiteral("OBS Virtual Camera") &&
                  (cameras->item(0)->flags() & Qt::ItemIsSelectable),
              "onglet Camera : cameras listees et selectionnables");
        cameras->setCurrentRow(1);
        auto* viewMode = dlg->findChild<QComboBox*>(QStringLiteral("relaiSourceViewMode"));
        if (viewMode) {
            viewMode->setCurrentIndex(viewMode->findData(QStringLiteral("tiles")));
            QCoreApplication::processEvents();
        }
        check(cameras->viewMode() == QListView::IconMode && !cameras->item(0)->icon().isNull() &&
                  !cameras->item(1)->icon().isNull(),
              "vignettes cameras presentes en mode tuiles");
        cameraUiOk = true;
        auto* nextBtn = dlg->findChild<QPushButton*>(QStringLiteral("relaiShareNext"));
        auto* launchBtn = dlg->findChild<QPushButton*>(QStringLiteral("relaiShareLaunch"));
        if (nextBtn)
            nextBtn->click();
        if (launchBtn)
            launchBtn->click();
    });
    const bool acceptedCamera = runShareDialog(nullptr, QJsonObject(), cameraSources, &cameraOut);
    check(cameraUiOk && acceptedCamera &&
              cameraOut.value(QStringLiteral("source")).toObject().value(QStringLiteral("kind")).toString() ==
                  QStringLiteral("camera") &&
              cameraOut.value(QStringLiteral("source")).toObject().value(QStringLiteral("name")).toString() ==
                  QStringLiteral("OBS Virtual Camera"),
          "source camera selectionnee transmise");
}

bool runOptionsTest(QApplication& app) {
    // Dialogue reglages : les deux toggles de sons de stream sont presents,
    // initialises depuis l'etat et renvoyes a l'enregistrement.
    bool optShareAudio = true;
    bool optExclude = false;
    bool optPlayStart = true;
    bool optPlayStop = true;
    QString optStartFile = QStringLiteral("C:/ancien/start.mp3");
    QString optStopFile = QStringLiteral("C:/ancien/stop.mp3");
    QString optLanguage = QStringLiteral("auto");
    bool optShowUpdateAlert = false;
    const QJsonObject optState{
        {QStringLiteral("language"), QStringLiteral("fr")},
        {QStringLiteral("shareAudioDefault"), true},
        {QStringLiteral("excludeTeamSpeak"), false},
        {QStringLiteral("playStreamStartSound"), false},
        {QStringLiteral("playStreamStopSound"), true},
        {QStringLiteral("streamStartSoundFile"), optStartFile},
        {QStringLiteral("streamStopSoundFile"), optStopFile},
        {QStringLiteral("showUpdateAlert"), true},
        {QStringLiteral("soundBank"),
         QJsonArray{QStringLiteral("stream-starting.mp3"), QStringLiteral("stream-starting2.mp3"),
                    QStringLiteral("stream-stopped.mp3")}},
    };
    QTimer::singleShot(50, [&]() {
        QDialog* dlg = findTopDialog(QStringLiteral("Relai - reglages"));
        if (!dlg) {
            check(false, "dialogue reglages trouve");
            app.exit(1);
            return;
        }
        auto* langCombo = dlg->findChild<QComboBox*>(QStringLiteral("relaiLanguage"));
        auto* shareDefault = dlg->findChild<QCheckBox*>(QStringLiteral("relaiShareAudioDefault"));
        check(langCombo && shareDefault && langCombo->findData(QStringLiteral("auto")) >= 0 &&
                  langCombo->findData(QStringLiteral("fr")) >= 0 && langCombo->findData(QStringLiteral("en")) >= 0 &&
                  langCombo->findData(QStringLiteral("es")) >= 0 && langCombo->findData(QStringLiteral("zh")) >= 0 &&
                  langCombo->findData(QStringLiteral("ru")) >= 0 && langCombo->count() == 6,
              "selecteur de langue present avec auto et les 5 packs");
        if (langCombo && shareDefault) {
            check(langCombo->itemText(langCombo->findData(QStringLiteral("es"))) == QString::fromUtf8("Español") &&
                      langCombo->itemText(langCombo->findData(QStringLiteral("zh"))) == QString::fromUtf8("简体中文") &&
                      langCombo->itemText(langCombo->findData(QStringLiteral("ru"))) == QString::fromUtf8("Русский"),
                  "noms natifs des packs de langue affiches");
            check(langCombo->currentData().toString() == QStringLiteral("fr"), "langue initiale sur le pack utilise");
            const QString autoExpected =
                QString::fromUtf8("Automatique (") +
                i18n::packDisplayName(i18n::resolveLanguage(QStringLiteral("auto"), i18n::teamSpeakLanguage())) +
                QStringLiteral(")");
            check(langCombo->itemText(langCombo->findData(QStringLiteral("auto"))) == autoExpected,
                  "option Automatique prefixee avec la langue resolue");
            check(langCombo->mapTo(dlg, QPoint(0, 0)).y() < shareDefault->mapTo(dlg, QPoint(0, 0)).y(),
                  "selecteur de langue en premiere position");
            langCombo->setCurrentIndex(langCombo->findData(QStringLiteral("en")));
        }
        auto* startChk = dlg->findChild<QCheckBox*>(QStringLiteral("relaiPlayStreamStartSound"));
        auto* stopChk = dlg->findChild<QCheckBox*>(QStringLiteral("relaiPlayStreamStopSound"));
        auto* updateAlertChk = dlg->findChild<QCheckBox*>(QStringLiteral("relaiShowUpdateAlert"));
        check(startChk && stopChk && updateAlertChk, "toggles sons stream et alerte mise a jour presents");
        if (startChk && stopChk && updateAlertChk) {
            check(startChk->text() == QStringLiteral("Jouer un son quand quelqu'un démarre un stream"),
                  "libelle toggle son demarrage");
            check(stopChk->text() == QStringLiteral("Jouer un son quand quelqu'un arrête un stream"),
                  "libelle toggle son arret");
            check(updateAlertChk->text() == QStringLiteral("Afficher l'alerte de nouvelle mise à jour"),
                  "libelle toggle alerte mise a jour");
            check(!startChk->isChecked() && stopChk->isChecked() && updateAlertChk->isChecked(),
                  "toggles initialises depuis l'etat");
            startChk->setChecked(true);
            stopChk->setChecked(false);
            updateAlertChk->setChecked(false);
        }
        auto* startEdit = dlg->findChild<QLineEdit*>(QStringLiteral("relaiStartSoundFile"));
        auto* stopEdit = dlg->findChild<QLineEdit*>(QStringLiteral("relaiStopSoundFile"));
        bool startLabel = false;
        bool stopLabel = false;
        for (QLabel* l : dlg->findChildren<QLabel*>()) {
            if (l->text() == QStringLiteral("Son joué au lancement d'un stream"))
                startLabel = true;
            if (l->text() == QStringLiteral("Son joué à l'arrêt d'un stream"))
                stopLabel = true;
        }
        check(startLabel && stopLabel, "labels des fichiers sons presents");
        check(startEdit && stopEdit, "inputs fichiers sons presents");
        auto* startBank = dlg->findChild<QComboBox*>(QStringLiteral("relaiStartSoundFileBank"));
        auto* stopBank = dlg->findChild<QComboBox*>(QStringLiteral("relaiStopSoundFileBank"));
        check(startBank && stopBank && startBank->findText(QStringLiteral("stream-starting2.mp3")) >= 0 &&
                  stopBank->findText(QStringLiteral("stream-stopped.mp3")) >= 0,
              "banque de sons integree proposee dans les reglages");
        if (startEdit && stopEdit) {
            check(startEdit->text() == QStringLiteral("C:/ancien/start.mp3") &&
                      stopEdit->text() == QStringLiteral("C:/ancien/stop.mp3"),
                  "chemins sons initialises depuis l'etat");
            startEdit->setText(QStringLiteral("C:/nouveau/start.mp3"));
            stopEdit->setText(QStringLiteral("C:/nouveau/stop.mp3"));
        }
        QPushButton* saveBtn = nullptr;
        for (QPushButton* b : dlg->findChildren<QPushButton*>()) {
            if (b->text() == QStringLiteral("Enregistrer"))
                saveBtn = b;
        }
        if (saveBtn)
            saveBtn->click();
    });
    const bool savedOptions =
        runOptionsDialog(nullptr, optState, &optShareAudio, &optExclude, &optPlayStart, &optPlayStop, &optStartFile,
                         &optStopFile, &optLanguage, &optShowUpdateAlert);
    check(savedOptions && optShareAudio && !optExclude && optPlayStart && !optPlayStop,
          "toggles sons stream renvoyes par Enregistrer");
    check(optStartFile == QStringLiteral("C:/nouveau/start.mp3") &&
              optStopFile == QStringLiteral("C:/nouveau/stop.mp3"),
          "chemins sons renvoyes par Enregistrer");
    check(optLanguage == QStringLiteral("en"), "langue choisie renvoyee par Enregistrer");
    check(!optShowUpdateAlert, "toggle alerte mise a jour renvoye par Enregistrer");
    return savedOptions;
}

} // namespace

int main(int argc, char** argv) {
    qputenv("QT_QPA_PLATFORM", "offscreen");
    QApplication app(argc, argv);
    i18n::setPreference(QStringLiteral("fr"));

    testSourceTileMode();
    const QJsonObject sources = buildShareSources();
    const bool accepted = runShareSourcesTest(app, sources);
    const bool acceptedRestore = runShareRestoreTest(app, sources);
    runShareCameraTest(app, sources);
    const bool savedOptions = runOptionsTest(app);
    std::printf("RESULT accepted=%d failures=%d\n", (accepted && acceptedRestore && savedOptions) ? 1 : 0, failures);
    return failures ? 1 : 0;
}
