#include "qt_shared.h"
#include "qt_contract_generated.h"
#include "i18n.h"

#include <QCheckBox>
#include <QComboBox>
#include <QDialog>
#include <QFileDialog>
#include <QFont>
#include <QGridLayout>
#include <QHBoxLayout>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QPushButton>
#include <QSignalBlocker>
#include <QSlider>
#include <QSpinBox>
#include <QStackedWidget>
#include <QTabWidget>
#include <QTimer>
#include <QVBoxLayout>

#include "source_tiles.h"
#include "stream_options.h"

namespace {

QLabel* sectionLabel(const QString& text, QWidget* parent) {
    auto* l = new QLabel(text, parent);
    QFont f = l->font();
    f.setBold(true);
    l->setFont(f);
    return l;
}

QWidget* fieldBox(const QString& label, QWidget* control, QWidget* parent) {
    auto* box = new QWidget(parent);
    auto* lay = new QVBoxLayout(box);
    lay->setContentsMargins(0, 0, 0, 0);
    lay->setSpacing(4);
    auto* lbl = new QLabel(label, box);
    lay->addWidget(lbl);
    lay->addWidget(control);
    return box;
}

QWidget* sliderRow(QWidget* parent, QSlider* slider, QLabel*& pctLabel) {
    auto* box = new QWidget(parent);
    auto* lay = new QHBoxLayout(box);
    lay->setContentsMargins(0, 0, 0, 0);
    lay->setSpacing(8);
    lay->addWidget(slider, 1);
    pctLabel = new QLabel(QStringLiteral("100%"), box);
    pctLabel->setMinimumWidth(38);
    lay->addWidget(pctLabel);
    return box;
}

} // namespace

bool runShareDialog(QWidget* parent, const QJsonObject& state, const QJsonObject& sources, QJsonObject* outPayload) {
    QDialog dlg(parent);
    dlg.setWindowTitle(trText("Relai - Partager"));
    dlg.setModal(true);
    dlg.resize(820, 640);

    auto* root = new QVBoxLayout(&dlg);
    root->setContentsMargins(18, 16, 18, 16);
    root->setSpacing(10);

    auto* stack = new QStackedWidget(&dlg);
    stack->setObjectName(QStringLiteral("relaiShareStack"));
    root->addWidget(stack, 1);
    auto* sourcePage = new QWidget(stack);
    sourcePage->setObjectName(QStringLiteral("relaiShareSourcePage"));
    auto* sourceLay = new QVBoxLayout(sourcePage);
    sourceLay->setContentsMargins(0, 0, 0, 0);
    sourceLay->setSpacing(10);
    auto* settingsPage = new QWidget(stack);
    settingsPage->setObjectName(QStringLiteral("relaiShareSettingsPage"));
    auto* settingsLay = new QVBoxLayout(settingsPage);
    settingsLay->setContentsMargins(0, 0, 0, 0);
    settingsLay->setSpacing(10);
    stack->addWidget(sourcePage);
    stack->addWidget(settingsPage);

    // Etape 1 : nom, curseur et selection de la source.
    auto* topRow = new QHBoxLayout();
    auto* nameLabel = new QLabel(trText("Nom du flux"), &dlg);
    auto* nameEdit = new QLineEdit(trText(kStreamDefaultName), &dlg);
    nameEdit->setObjectName(QStringLiteral("relaiShareName"));
    nameEdit->setMaxLength(kStreamNameMaxLength);
    auto* cursorChk = new QCheckBox(trText("Afficher le curseur"), &dlg);
    cursorChk->setObjectName(QStringLiteral("relaiShareCursor"));
    cursorChk->setChecked(true);
    topRow->addWidget(nameLabel);
    topRow->addWidget(nameEdit, 1);
    topRow->addSpacing(12);
    topRow->addWidget(cursorChk);
    sourceLay->addLayout(topRow);

    auto* sourceHeader = new QHBoxLayout();
    auto* srcLabel = new QLabel(trText("Source"), &dlg);
    auto* viewLabel = new QLabel(trText("Affichage"), &dlg);
    auto* viewMode = new QComboBox(&dlg);
    viewMode->setObjectName(QStringLiteral("relaiSourceViewMode"));
    viewMode->addItem(trText("Liste"), QStringLiteral("list"));
    viewMode->addItem(trText("Tuiles"), QStringLiteral("tiles"));
    sourceHeader->addWidget(srcLabel);
    sourceHeader->addStretch(1);
    sourceHeader->addWidget(viewLabel);
    sourceHeader->addWidget(viewMode);
    sourceLay->addLayout(sourceHeader);

    auto* srcTabs = new QTabWidget(&dlg);
    srcTabs->setObjectName(QStringLiteral("relaiSourceTabs"));
    srcTabs->setMinimumHeight(300);
    auto* screensList = new SourceListWidget(QStringLiteral("screen"), srcTabs);
    screensList->setObjectName(QStringLiteral("relaiSourceScreens"));
    auto* windowsList = new SourceListWidget(QStringLiteral("window"), srcTabs);
    windowsList->setObjectName(QStringLiteral("relaiSourceWindows"));
    auto* camerasList = new SourceListWidget(QStringLiteral("camera"), srcTabs);
    camerasList->setObjectName(QStringLiteral("relaiSourceCameras"));

    screensList->addSourceItem(trText("Ecran entier (tous les moniteurs)"), QStringLiteral("screen"),
                               QVariantMap{{QLatin1String(qt_contract::kKind), QStringLiteral("screen")}});
    for (const QJsonValue& v : sources.value(QLatin1String(qt_contract::kMonitors)).toArray()) {
        const QJsonObject mon = v.toObject();
        const QJsonObject src = mon.value(QLatin1String(qt_contract::kSource)).toObject();
        const QRect rect(src[QLatin1String(qt_contract::kLeft)].toInt(), src[QLatin1String(qt_contract::kTop)].toInt(),
                         src[QLatin1String(qt_contract::kWidth)].toInt(),
                         src[QLatin1String(qt_contract::kHeight)].toInt());
        screensList->addSourceItem(mon.value(QLatin1String(qt_contract::kLabel)).toString(), QStringLiteral("monitor"),
                                   src.toVariantMap(), rect);
    }
    for (const QJsonValue& v : sources.value(QLatin1String(qt_contract::kWindows)).toArray()) {
        const QString title = v.toString();
        if (title.isEmpty())
            continue;
        windowsList->addSourceItem(trText("Fenetre : ") + title, QStringLiteral("window"),
                                   QVariantMap{{QLatin1String(qt_contract::kKind), QStringLiteral("window")},
                                               {QLatin1String(qt_contract::kTitle), title}},
                                   QRect(), title);
    }
    bool hasCameras = false;
    for (const QJsonValue& v : sources.value(QLatin1String(qt_contract::kCameras)).toArray()) {
        const QString name = v.toString();
        if (name.isEmpty())
            continue;
        hasCameras = true;
        camerasList->addSourceItem(name, QStringLiteral("camera"),
                                   QVariantMap{{QLatin1String(qt_contract::kKind), QStringLiteral("camera")},
                                               {QLatin1String(qt_contract::kName), name}});
    }
    if (!hasCameras)
        camerasList->addPlaceholderItem(trText("Aucune camera detectee (capture camera non disponible)"));
    if (screensList->count() > 0)
        screensList->setCurrentRow(0);
    if (windowsList->count() > 0)
        windowsList->setCurrentRow(0);
    srcTabs->addTab(screensList, trText("\u00c9crans"));
    srcTabs->addTab(windowsList, trText("Fen\u00eatres"));
    srcTabs->addTab(camerasList, trText("Cam\u00e9ra"));
    QObject::connect(viewMode, QOverload<int>::of(&QComboBox::currentIndexChanged), &dlg,
                     [viewMode, screensList, windowsList, camerasList](int) {
                         const bool tiles = viewMode->currentData().toString() == QLatin1String("tiles");
                         screensList->setTileMode(tiles);
                         windowsList->setTileMode(tiles);
                         camerasList->setTileMode(tiles);
                     });
    viewMode->setCurrentIndex(viewMode->findData(QStringLiteral("tiles")));
    screensList->schedulePreviews();
    windowsList->schedulePreviews();
    camerasList->schedulePreviews();
    sourceLay->addWidget(srcTabs, 1);

    auto* sourceBtnRow = new QHBoxLayout();
    auto* closeBtn = new QPushButton(trText("Fermer"), sourcePage);
    auto* nextBtn = new QPushButton(trText("Suivant"), sourcePage);
    nextBtn->setObjectName(QStringLiteral("relaiShareNext"));
    nextBtn->setDefault(true);
    sourceBtnRow->addStretch(1);
    sourceBtnRow->addWidget(closeBtn);
    sourceBtnRow->addWidget(nextBtn);
    sourceLay->addLayout(sourceBtnRow);

    // Parametres video (etape 2)
    auto* grid = new QGridLayout();
    grid->setHorizontalSpacing(10);
    grid->setVerticalSpacing(8);

    auto* resolution = new QComboBox(&dlg);
    resolution->setObjectName(QStringLiteral("relaiShareResolution"));
    for (const StreamTextOption& opt : kStreamResolutionOptions)
        resolution->addItem(trText(opt.label), QString::fromLatin1(opt.value));
    resolution->setCurrentIndex(resolution->findData(QString::fromLatin1(kStreamDefaultResolution)));
    auto* fps = new QComboBox(&dlg);
    fps->setObjectName(QStringLiteral("relaiShareFps"));
    for (const StreamIntOption& opt : kStreamFpsOptions)
        fps->addItem(QString::fromLatin1(opt.label), opt.value);
    fps->setCurrentIndex(fps->findData(kStreamDefaultFps));
    auto* codec = new QComboBox(&dlg);
    codec->setObjectName(QStringLiteral("relaiShareCodec"));
    for (const StreamTextOption& opt : kStreamCodecOptions)
        codec->addItem(trText(opt.label), QString::fromLatin1(opt.value));
    codec->setCurrentIndex(codec->findData(QString::fromLatin1(kStreamDefaultCodec)));
    streamPopulateFpsCombo(fps, codec->currentData().toString(), fps->currentData().toInt());
    auto* hwChk = new QCheckBox(trText("Encodage materiel (GPU)"), &dlg);
    hwChk->setObjectName(QStringLiteral("relaiShareHardware"));
    auto* debugChk = new QCheckBox(trText("Logging"), &dlg);
    debugChk->setObjectName(QStringLiteral("relaiShareDebug"));
    debugChk->setToolTip(trText("Désactivé : journalise seulement les lignes INFO et ERREUR. Activé : ajoute les WARN, "
                                "DEBUG et toutes les lignes rx/tx."));

    auto* bitrate = new QSpinBox(&dlg);
    bitrate->setObjectName(QStringLiteral("relaiShareBitrate"));
    bitrate->setRange(kStreamBitrateMinKbps, kStreamBitrateMaxKbps);
    bitrate->setSingleStep(kStreamBitrateStepKbps);
    bitrate->setValue(kStreamDefaultBitrateKbps);
    auto* audioBitrate = new QComboBox(&dlg);
    audioBitrate->setObjectName(QStringLiteral("relaiShareAudioBitrate"));
    for (const StreamIntOption& opt : kStreamAudioBitrateOptions)
        audioBitrate->addItem(QString::fromLatin1(opt.label), opt.value);
    audioBitrate->setCurrentIndex(audioBitrate->findData(kStreamDefaultAudioBitrateKbps));
    auto* privacy = new QComboBox(&dlg);
    privacy->setObjectName(QStringLiteral("relaiSharePrivacy"));
    for (const StreamIntOption& opt : kStreamAccessibilityOptions)
        privacy->addItem(trText(opt.label), opt.value);
    auto* mode = new QComboBox(&dlg);
    mode->addItem(trText("P2P"));
    auto* viewerLimit = new QSpinBox(&dlg);
    viewerLimit->setObjectName(QStringLiteral("relaiShareViewerLimit"));
    viewerLimit->setRange(0, kStreamViewerLimitMax);
    viewerLimit->setValue(0);

    // Derniers reglages utilises (config.json cote Go) : pre-remplit les
    // inputs du dialogue a l'ouverture.
    const QJsonObject last = state.value(QLatin1String(qt_contract::kLastStream)).toObject();
    if (!last.isEmpty()) {
        if (last.contains(QLatin1String(qt_contract::kName))) {
            const QString savedName = last.value(QLatin1String(qt_contract::kName)).toString();
            if (!savedName.isEmpty())
                nameEdit->setText(savedName);
        }
        if (last.contains(QLatin1String(qt_contract::kHideCursor)))
            cursorChk->setChecked(!last.value(QLatin1String(qt_contract::kHideCursor)).toBool());
        if (last.contains(QLatin1String(qt_contract::kDebug)))
            debugChk->setChecked(last.value(QLatin1String(qt_contract::kDebug)).toBool());
        if (last.contains(QLatin1String(qt_contract::kResolution))) {
            const QString savedRes = last.value(QLatin1String(qt_contract::kResolution)).toString();
            const int ri = resolution->findData(savedRes);
            if (ri >= 0)
                resolution->setCurrentIndex(ri);
        }
        if (last.contains(QLatin1String(qt_contract::kFps))) {
            const int fi = fps->findData(last.value(QLatin1String(qt_contract::kFps)).toInt());
            if (fi >= 0)
                fps->setCurrentIndex(fi);
        }
        if (last.contains(QLatin1String(qt_contract::kVideoCodec))) {
            const int ci = codec->findData(last.value(QLatin1String(qt_contract::kVideoCodec)).toString());
            if (ci >= 0)
                codec->setCurrentIndex(ci);
        }
        if (last.contains(QLatin1String(qt_contract::kHardware)))
            hwChk->setChecked(last.value(QLatin1String(qt_contract::kHardware)).toBool());
        if (last.contains(QLatin1String(qt_contract::kBitrate)))
            bitrate->setValue(streamBitrateBpsToKbps(last.value(QLatin1String(qt_contract::kBitrate)).toInt()));
        if (last.contains(QLatin1String(qt_contract::kAudioBitrateKbps))) {
            const int ai = audioBitrate->findData(last.value(QLatin1String(qt_contract::kAudioBitrateKbps)).toInt());
            if (ai >= 0)
                audioBitrate->setCurrentIndex(ai);
        }
        if (last.contains(QLatin1String(qt_contract::kAccessibility))) {
            const int pi = privacy->findData(last.value(QLatin1String(qt_contract::kAccessibility)).toInt());
            if (pi >= 0)
                privacy->setCurrentIndex(pi);
        }
        if (last.contains(QLatin1String(qt_contract::kViewerLimit)))
            viewerLimit->setValue(last.value(QLatin1String(qt_contract::kViewerLimit)).toInt());
    }
    streamPopulateFpsCombo(fps, codec->currentData().toString(), fps->currentData().toInt());

    settingsLay->addWidget(sectionLabel(trText("Vidéo"), &dlg));
    grid->addWidget(fieldBox(trText("Résolution"), resolution, &dlg), 0, 0);
    grid->addWidget(fieldBox(trText("FPS"), fps, &dlg), 0, 1);
    grid->addWidget(fieldBox(trText("Codec"), codec, &dlg), 0, 2);
    grid->addWidget(hwChk, 0, 3, Qt::AlignBottom);
    grid->addWidget(fieldBox(trText("Débit vidéo (Kbps)"), bitrate, &dlg), 1, 0);
    grid->addWidget(fieldBox(trText("Confidentialité"), privacy, &dlg), 1, 1);
    grid->addWidget(fieldBox(trText("Connexion"), mode, &dlg), 1, 2);
    grid->addWidget(fieldBox(trText("Limite spectateurs"), viewerLimit, &dlg), 1, 3);
    grid->setColumnStretch(0, 1);
    grid->setColumnStretch(1, 1);
    grid->setColumnStretch(2, 1);
    grid->setColumnStretch(3, 1);
    settingsLay->addLayout(grid);

    // Verification materielle par codec : fournie par Go (sondes reelles en
    // arriere-plan, cachees par chemin ffmpeg) ; le controle est desactive et
    // decoche si le codec choisi n'a pas d'encodeur materiel verifie.
    // (Le detail des encodeurs verifies est expose dans l'infobulle, y compris
    // quand VP8 est selectionne.)
    QJsonObject hwSupport = sources.value(QLatin1String(qt_contract::kHardwareCodecs)).toObject();
    bool hwPending = sources.value(QLatin1String(qt_contract::kHardwarePending)).toBool();
    auto updateHardware = [&]() {
        const QString id = codec->currentData().toString();
        const QString encoder = hwSupport.value(id).toString();
        const bool available = hwPending ? (id != QLatin1String(kStreamCodecVp8)) : !encoder.isEmpty();
        hwChk->setEnabled(available);
        if (!available)
            hwChk->setChecked(false);
        if (hwPending) {
            hwChk->setToolTip(trText("Verification du materiel (GPU) en cours..."));
        } else if (available) {
            hwChk->setToolTip(trText("Encodeur materiel verifie : ") + encoder);
        } else {
            QString detail = trText("Aucun encodeur materiel verifie pour ce codec (repli logiciel)");
            if (id == QLatin1String(kStreamCodecVp8)) {
                detail = trText("VP8 n'a pas d'encodeur materiel GPU : choisissez H264 ou AV1");
            }
            QStringList avail;
            for (const char* key : {"h264", "av1", "vp9"}) {
                const QString enc = hwSupport.value(QLatin1String(key)).toString();
                if (!enc.isEmpty())
                    avail.append(QString::fromLatin1(key) + QStringLiteral("=") + enc);
            }
            if (!avail.isEmpty())
                detail += trText(" (disponibles : ") + avail.join(trText(", ")) + QStringLiteral(")");
            hwChk->setToolTip(detail);
        }
    };
    QObject::connect(codec, QOverload<int>::of(&QComboBox::currentIndexChanged), &dlg,
                     [&updateHardware, fps, codec](int) {
                         streamPopulateFpsCombo(fps, codec->currentData().toString(), fps->currentData().toInt());
                         updateHardware();
                     });
    updateHardware();
    QTimer hwTimer(&dlg);
    hwTimer.setInterval(120);
    QObject::connect(&hwTimer, &QTimer::timeout, &dlg, [&]() {
        const QString resp = qtCommand(QLatin1String(qt_contract::kCmdHardwareCodecs));
        const QJsonDocument doc = QJsonDocument::fromJson(resp.toUtf8());
        if (!doc.isObject())
            return;
        const QJsonObject obj = doc.object();
        hwSupport = obj.value(QLatin1String(qt_contract::kHardwareCodecs)).toObject();
        hwPending = obj.value(QLatin1String(qt_contract::kHardwarePending)).toBool(false);
        updateHardware();
        if (!hwPending)
            hwTimer.stop();
    });
    if (hwPending)
        hwTimer.start();

    // Audio
    settingsLay->addSpacing(12);
    settingsLay->addWidget(sectionLabel(trText("Audio"), &dlg));
    auto* audioTop = new QHBoxLayout();
    auto* audioChk = new QCheckBox(trText("Partager le son systeme"), &dlg);
    audioChk->setObjectName(QStringLiteral("relaiShareAudio"));
    audioChk->setChecked(state.value(QLatin1String(qt_contract::kShareAudioDefault)).toBool());
    auto* audioModeLabel = new QLabel(trText("Audio des applications"), &dlg);
    auto* audioMode = new QComboBox(&dlg);
    audioMode->setObjectName(QStringLiteral("relaiShareAudioMode"));
    audioMode->addItems({trText("Tous les sons systeme (hors TeamSpeak)"), trText("Applications selectionnees")});
    audioTop->addWidget(audioChk);
    audioTop->addStretch(1);
    audioTop->addWidget(audioModeLabel);
    audioTop->addWidget(audioMode);
    settingsLay->addLayout(audioTop);

    auto* audioBitrateRow = new QHBoxLayout();
    auto* audioBitrateLabel = new QLabel(trText("Débit audio (Kbps)"), &dlg);
    audioBitrateRow->addWidget(audioBitrateLabel);
    audioBitrateRow->addWidget(audioBitrate);
    audioBitrateRow->addStretch(1);
    settingsLay->addLayout(audioBitrateRow);

    auto* masterRow = new QHBoxLayout();
    auto* masterSlider = new QSlider(Qt::Horizontal, &dlg);
    masterSlider->setObjectName(QStringLiteral("relaiShareMasterVolume"));
    masterSlider->setRange(0, 100);
    masterSlider->setValue(100);
    auto* masterPct = new QLabel(QStringLiteral("100%"), &dlg);
    masterPct->setMinimumWidth(38);
    QObject::connect(masterSlider, &QSlider::valueChanged, masterPct,
                     [masterPct](int v) { masterPct->setText(QString::number(v) + "%"); });
    masterRow->addWidget(new QLabel(trText("Volume principal"), &dlg));
    masterRow->addWidget(masterSlider, 1);
    masterRow->addWidget(masterPct);
    settingsLay->addLayout(masterRow);

    auto* appsTitle = new QLabel(trText("Applications audio actives"), &dlg);
    settingsLay->addWidget(appsTitle);

    struct AppRow {
        QCheckBox* chk = nullptr;
        QSlider* slider = nullptr;
        uint32_t pid = 0;
        QString name;
    };
    QList<AppRow> appRows;
    auto* appsBox = new QWidget(&dlg);
    auto* appsLay = new QVBoxLayout(appsBox);
    appsLay->setContentsMargins(0, 0, 0, 0);
    appsLay->setSpacing(4);
    const QJsonArray audioApps = sources.value(QLatin1String(qt_contract::kAudioApps)).toArray();
    for (const QJsonValue& v : audioApps) {
        if (appRows.size() >= 7)
            break;
        const QJsonObject app = v.toObject();
        AppRow row;
        row.pid = static_cast<uint32_t>(app.value(QLatin1String(qt_contract::kPid)).toDouble());
        row.name = app.value(QLatin1String(qt_contract::kName)).toString();
        auto* rowW = new QWidget(appsBox);
        auto* rowLay = new QHBoxLayout(rowW);
        rowLay->setContentsMargins(0, 0, 0, 0);
        rowLay->setSpacing(8);
        row.chk = new QCheckBox(row.name, rowW);
        row.chk->setChecked(true);
        row.chk->setMinimumWidth(180);
        row.slider = new QSlider(Qt::Horizontal, rowW);
        row.slider->setRange(0, 100);
        row.slider->setValue(100);
        QLabel* pct = nullptr;
        QWidget* sr = sliderRow(rowW, row.slider, pct);
        rowLay->addWidget(row.chk, 0);
        rowLay->addWidget(sr, 1);
        appsLay->addWidget(rowW);
        appRows.append(row);
        QObject::connect(row.chk, &QCheckBox::toggled, rowW, [row](bool on) {
            if (row.slider)
                row.slider->setEnabled(on);
        });
    }
    if (appRows.isEmpty()) {
        appsLay->addWidget(
            new QLabel(trText("Aucune application audio active detectee (mode systeme disponible)."), appsBox));
    }
    settingsLay->addWidget(appsBox, 1);
    settingsLay->addWidget(sectionLabel(trText("Debug"), &dlg));
    settingsLay->addWidget(debugChk, 0, Qt::AlignLeft);

    auto updateAudio = [=]() {
        const bool on = audioChk->isChecked();
        audioMode->setEnabled(on);
        audioBitrate->setEnabled(on);
        masterSlider->setEnabled(on);
        masterPct->setEnabled(on);
        const bool selected = on && audioMode->currentIndex() == 1;
        for (const AppRow& row : appRows) {
            row.chk->setEnabled(selected);
            row.slider->setEnabled(selected && row.chk->isChecked());
        }
    };
    QObject::connect(audioChk, &QCheckBox::toggled, &dlg, [updateAudio](bool) { updateAudio(); });
    QObject::connect(audioMode, QOverload<int>::of(&QComboBox::currentIndexChanged), &dlg,
                     [updateAudio](int) { updateAudio(); });
    if (!last.isEmpty()) {
        if (last.contains(QLatin1String(qt_contract::kAudio)))
            audioChk->setChecked(last.value(QLatin1String(qt_contract::kAudio)).toBool());
        if (last.contains(QLatin1String(qt_contract::kAudioMode))) {
            const int mi =
                last.value(QLatin1String(qt_contract::kAudioMode)).toString() == QLatin1String("selected") ? 1 : 0;
            audioMode->setCurrentIndex(mi);
        }
        if (last.contains(QLatin1String(qt_contract::kMasterVolume)))
            masterSlider->setValue(last.value(QLatin1String(qt_contract::kMasterVolume)).toInt());
    }
    updateAudio();

    // Boutons etape 2
    auto* btnRow = new QHBoxLayout();
    btnRow->addStretch(1);
    auto* cancelBtn = new QPushButton(trText("Annuler"), settingsPage);
    auto* shareBtn = new QPushButton(trText("Lancer le stream"), settingsPage);
    shareBtn->setObjectName(QStringLiteral("relaiShareLaunch"));
    btnRow->addWidget(cancelBtn);
    btnRow->addWidget(shareBtn);
    settingsLay->addLayout(btnRow);

    QObject::connect(closeBtn, &QPushButton::clicked, &dlg, &QDialog::reject);
    QObject::connect(cancelBtn, &QPushButton::clicked, &dlg, &QDialog::reject);
    QObject::connect(nextBtn, &QPushButton::clicked, &dlg, [stack, nextBtn, shareBtn]() {
        stack->setCurrentIndex(1);
        nextBtn->setDefault(false);
        shareBtn->setDefault(true);
        shareBtn->setFocus();
    });
    QObject::connect(shareBtn, &QPushButton::clicked, &dlg, [&]() {
        if (!outPayload) {
            dlg.accept();
            return;
        }
        auto currentSource = [&]() -> QJsonObject {
            auto isSelectable = [](QListWidgetItem* it) { return it && (it->flags() & Qt::ItemIsSelectable); };
            auto* active = qobject_cast<QListWidget*>(srcTabs->currentWidget());
            if (active && isSelectable(active->currentItem())) {
                return QJsonObject::fromVariantMap(active->currentItem()->data(Qt::UserRole + 1).toMap());
            }
            for (QListWidget* list : {screensList, windowsList, camerasList}) {
                if (isSelectable(list->currentItem())) {
                    return QJsonObject::fromVariantMap(list->currentItem()->data(Qt::UserRole + 1).toMap());
                }
            }
            return QJsonObject{{QLatin1String(qt_contract::kKind), QStringLiteral("screen")}};
        };
        QJsonObject source = currentSource();
        if (source.value(QLatin1String(qt_contract::kKind)).toString().isEmpty())
            source[QLatin1String(qt_contract::kKind)] = QStringLiteral("screen");
        source[QLatin1String(qt_contract::kHideCursor)] = !cursorChk->isChecked();

        QJsonObject p;
        p[QLatin1String(qt_contract::kName)] = nameEdit->text().trimmed();
        p[QLatin1String(qt_contract::kSource)] = source;
        p[QLatin1String(qt_contract::kResolution)] = resolution->currentData().toString();
        p[QLatin1String(qt_contract::kFps)] = fps->currentData().toInt();
        p[QLatin1String(qt_contract::kVideoCodec)] = codec->currentData().toString();
        p[QLatin1String(qt_contract::kHardware)] = hwChk->isChecked();
        p[QLatin1String(qt_contract::kBitrate)] = streamBitrateKbpsToBps(bitrate->value());
        p[QLatin1String(qt_contract::kAudioBitrateKbps)] = audioBitrate->currentData().toInt();
        p[QLatin1String(qt_contract::kAccessibility)] = privacy->currentData().toInt();
        p[QLatin1String(qt_contract::kViewerLimit)] = viewerLimit->value();
        p[QLatin1String(qt_contract::kAudio)] = audioChk->isChecked();
        p[QLatin1String(qt_contract::kAudioMode)] =
            audioMode->currentIndex() == 1 ? QStringLiteral("selected") : QStringLiteral("all");
        p[QLatin1String(qt_contract::kMasterVolume)] = masterSlider->value();
        p[QLatin1String(qt_contract::kDebug)] = debugChk->isChecked();
        QJsonArray apps;
        for (const AppRow& row : appRows) {
            if (!row.chk->isChecked())
                continue;
            QJsonObject a;
            a[QLatin1String(qt_contract::kPid)] = static_cast<double>(row.pid);
            a[QLatin1String(qt_contract::kName)] = row.name;
            a[QLatin1String(qt_contract::kVolume)] = row.slider->value();
            apps.append(a);
        }
        p[QLatin1String(qt_contract::kAudioApps)] = apps;
        *outPayload = p;
        dlg.accept();
    });
    for (QListWidget* list : {screensList, windowsList, camerasList}) {
        QObject::connect(list, &QListWidget::itemDoubleClicked, &dlg,
                         [nextBtn](QListWidgetItem*) { nextBtn->click(); });
    }

    if (qtDebugMarker(QStringLiteral("qt_shot_dialogs"))) {
        QTimer::singleShot(700, &dlg, [&dlg]() {
            dlg.grab().save(qtDataDir() + "/qt_share.png");
            dlg.reject();
        });
    }
    return dlg.exec() == QDialog::Accepted;
}

bool runOptionsDialog(QWidget* parent, const QJsonObject& state, bool* outShareAudio, bool* outExclude,
                      bool* outPlayStreamStartSound, bool* outPlayStreamStopSound, QString* outStreamStartSoundFile,
                      QString* outStreamStopSoundFile, QString* outLanguage, bool* outShowUpdateAlert) {
    if (state.contains(QLatin1String(qt_contract::kLanguage)))
        i18n::setPreference(state.value(QLatin1String(qt_contract::kLanguage)).toString(QStringLiteral("auto")));
    QDialog dlg(parent);
    dlg.setWindowTitle(trText("Relai - reglages"));
    dlg.setModal(true);
    dlg.resize(620, 430);

    auto* root = new QVBoxLayout(&dlg);
    root->setContentsMargins(18, 16, 18, 16);
    root->setSpacing(10);

    auto* languageRow = new QHBoxLayout();
    auto* languageLabel = new QLabel(trText("Langue"), &dlg);
    auto* languageCombo = new QComboBox(&dlg);
    languageCombo->setObjectName(QStringLiteral("relaiLanguage"));
    languageCombo->setToolTip(trText("Langue de l'interface. Automatique suit le pack de langue TeamSpeak."));
    const QString autoCode = i18n::resolveLanguage(QStringLiteral("auto"), i18n::teamSpeakLanguage());
    languageCombo->addItem(trText("Automatique") + QStringLiteral(" (%1)").arg(i18n::packDisplayName(autoCode)),
                           QStringLiteral("auto"));
    for (const QString& code : i18n::availablePacks())
        languageCombo->addItem(i18n::packDisplayName(code), code);
    const int languageIndex =
        languageCombo->findData(state.value(QLatin1String(qt_contract::kLanguage)).toString(QStringLiteral("auto")));
    languageCombo->setCurrentIndex(languageIndex >= 0 ? languageIndex : 0);
    languageRow->addWidget(languageLabel);
    languageRow->addWidget(languageCombo, 1);
    root->addLayout(languageRow);
    root->addSpacing(6);

    auto* shareChk = new QCheckBox(trText("Partager le son systeme par defaut"), &dlg);
    shareChk->setObjectName(QStringLiteral("relaiShareAudioDefault"));
    shareChk->setChecked(state.value(QLatin1String(qt_contract::kShareAudioDefault)).toBool());
    auto* excludeChk = new QCheckBox(trText("Exclure l'audio TeamSpeak du flux (recommande)"), &dlg);
    excludeChk->setChecked(state.value(QLatin1String(qt_contract::kExcludeTeamSpeak)).toBool());
    auto* startSoundChk = new QCheckBox(trText("Jouer un son quand quelqu'un démarre un stream"), &dlg);
    startSoundChk->setObjectName(QStringLiteral("relaiPlayStreamStartSound"));
    startSoundChk->setChecked(state.value(QLatin1String(qt_contract::kPlayStreamStartSound)).toBool(true));
    auto* stopSoundChk = new QCheckBox(trText("Jouer un son quand quelqu'un arrête un stream"), &dlg);
    stopSoundChk->setObjectName(QStringLiteral("relaiPlayStreamStopSound"));
    stopSoundChk->setChecked(state.value(QLatin1String(qt_contract::kPlayStreamStopSound)).toBool(true));
    auto* updateAlertChk = new QCheckBox(trText("Afficher l'alerte de nouvelle mise à jour"), &dlg);
    updateAlertChk->setObjectName(QStringLiteral("relaiShowUpdateAlert"));
    updateAlertChk->setChecked(state.value(QLatin1String(qt_contract::kShowUpdateAlert)).toBool(true));

    auto addSoundFileRow = [&](const QString& labelText, const QString& objectName, const QString& initial,
                               const QString& dialogTitle, const QString& placeholder) {
        auto* row = new QHBoxLayout();
        auto* label = new QLabel(labelText, &dlg);
        auto* combo = new QComboBox(&dlg);
        combo->setEditable(true);
        combo->setInsertPolicy(QComboBox::NoInsert);
        combo->setObjectName(objectName + QStringLiteral("Bank"));
        const QJsonArray bank = state.value(QLatin1String(qt_contract::kSoundBank)).toArray();
        for (const QJsonValue& value : bank) {
            const QString name = value.toString().trimmed();
            if (!name.isEmpty() && combo->findText(name) < 0)
                combo->addItem(name);
        }
        combo->setEditText(initial);
        if (QLineEdit* edit = combo->lineEdit()) {
            edit->setObjectName(objectName);
            edit->setPlaceholderText(placeholder);
        }
        auto* browse = new QPushButton(trText("Parcourir..."), &dlg);
        QObject::connect(browse, &QPushButton::clicked, &dlg, [&dlg, combo, dialogTitle]() {
            const QString path =
                QFileDialog::getOpenFileName(&dlg, dialogTitle, combo->currentText(), trText("Fichiers MP3 (*.mp3)"));
            if (!path.isEmpty())
                combo->setEditText(path);
        });
        row->addWidget(label);
        row->addWidget(combo, 1);
        row->addWidget(browse);
        root->addLayout(row);
        return combo;
    };

    root->addSpacing(4);
    root->addWidget(shareChk);
    root->addWidget(excludeChk);
    root->addSpacing(6);
    root->addWidget(startSoundChk);
    auto* startFileCombo =
        addSoundFileRow(trText("Son joué au lancement d'un stream"), QStringLiteral("relaiStartSoundFile"),
                        state.value(QLatin1String(qt_contract::kStreamStartSoundFile)).toString(),
                        trText("Choisir le son de lancement d'un stream"), trText("Son intégré (stream-starting.mp3)"));
    root->addWidget(stopSoundChk);
    auto* stopFileCombo =
        addSoundFileRow(trText("Son joué à l'arrêt d'un stream"), QStringLiteral("relaiStopSoundFile"),
                        state.value(QLatin1String(qt_contract::kStreamStopSoundFile)).toString(),
                        trText("Choisir le son d'arrêt d'un stream"), trText("Son intégré (stream-stopped.mp3)"));
    root->addSpacing(6);
    root->addWidget(updateAlertChk);
    root->addStretch(1);

    auto* btnRow = new QHBoxLayout();
    btnRow->addStretch(1);
    auto* closeBtn = new QPushButton(trText("Fermer"), &dlg);
    closeBtn->setObjectName(QStringLiteral("relaiOptionsClose"));
    auto* saveBtn = new QPushButton(trText("Enregistrer"), &dlg);
    saveBtn->setObjectName(QStringLiteral("relaiOptionsSave"));
    saveBtn->setDefault(true);
    btnRow->addWidget(closeBtn);
    btnRow->addWidget(saveBtn);
    root->addLayout(btnRow);

    bool saved = false;
    QObject::connect(closeBtn, &QPushButton::clicked, &dlg, &QDialog::reject);
    QObject::connect(saveBtn, &QPushButton::clicked, &dlg, [&]() {
        if (outShareAudio)
            *outShareAudio = shareChk->isChecked();
        if (outExclude)
            *outExclude = excludeChk->isChecked();
        if (outPlayStreamStartSound)
            *outPlayStreamStartSound = startSoundChk->isChecked();
        if (outPlayStreamStopSound)
            *outPlayStreamStopSound = stopSoundChk->isChecked();
        if (outStreamStartSoundFile)
            *outStreamStartSoundFile = startFileCombo->currentText().trimmed();
        if (outStreamStopSoundFile)
            *outStreamStopSoundFile = stopFileCombo->currentText().trimmed();
        if (outLanguage)
            *outLanguage = languageCombo->currentData().toString();
        if (outShowUpdateAlert)
            *outShowUpdateAlert = updateAlertChk->isChecked();
        saved = true;
        dlg.accept();
    });
    if (qtDebugMarker(QStringLiteral("qt_shot_dialogs"))) {
        QTimer::singleShot(700, &dlg, [&dlg]() {
            dlg.grab().save(qtDataDir() + "/qt_options.png");
            dlg.reject();
        });
    }
    dlg.exec();
    return saved;
}
