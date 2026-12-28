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

struct ShareAppRow {
    QCheckBox* chk = nullptr;
    QSlider* slider = nullptr;
    uint32_t pid = 0;
    QString name;
};

struct ShareForm {
    QDialog* dlg = nullptr;
    QStackedWidget* stack = nullptr;
    QLineEdit* nameEdit = nullptr;
    QCheckBox* cursorChk = nullptr;
    QComboBox* viewMode = nullptr;
    QTabWidget* srcTabs = nullptr;
    SourceListWidget* screensList = nullptr;
    SourceListWidget* windowsList = nullptr;
    SourceListWidget* camerasList = nullptr;
    QComboBox* resolution = nullptr;
    QComboBox* fps = nullptr;
    QComboBox* codec = nullptr;
    QCheckBox* hwChk = nullptr;
    QCheckBox* debugChk = nullptr;
    QSpinBox* bitrate = nullptr;
    QComboBox* audioBitrate = nullptr;
    QComboBox* privacy = nullptr;
    QSpinBox* viewerLimit = nullptr;
    QCheckBox* audioChk = nullptr;
    QComboBox* audioMode = nullptr;
    QSlider* masterSlider = nullptr;
    QLabel* masterPct = nullptr;
    QList<ShareAppRow> appRows;
    QJsonObject hwSupport;
    bool hwPending = false;
    QPushButton* closeBtn = nullptr;
    QPushButton* nextBtn = nullptr;
    QPushButton* cancelBtn = nullptr;
    QPushButton* shareBtn = nullptr;
};

void updateShareHardware(ShareForm& f) {
    const QString id = f.codec->currentData().toString();
    const QString encoder = f.hwSupport.value(id).toString();
    const bool available = f.hwPending ? (id != QLatin1String(kStreamCodecVp8)) : !encoder.isEmpty();
    f.hwChk->setEnabled(available);
    if (!available)
        f.hwChk->setChecked(false);
    if (f.hwPending) {
        f.hwChk->setToolTip(trText("Verification du materiel (GPU) en cours..."));
    } else if (available) {
        f.hwChk->setToolTip(trText("Encodeur materiel verifie : ") + encoder);
    } else {
        QString detail = trText("Aucun encodeur materiel verifie pour ce codec (repli logiciel)");
        if (id == QLatin1String(kStreamCodecVp8)) {
            detail = trText("VP8 n'a pas d'encodeur materiel GPU : choisissez H264 ou AV1");
        }
        QStringList avail;
        for (const char* key : {"h264", "av1", "vp9"}) {
            const QString enc = f.hwSupport.value(QLatin1String(key)).toString();
            if (!enc.isEmpty())
                avail.append(QString::fromLatin1(key) + QStringLiteral("=") + enc);
        }
        if (!avail.isEmpty())
            detail += trText(" (disponibles : ") + avail.join(trText(", ")) + QStringLiteral(")");
        f.hwChk->setToolTip(detail);
    }
}

void updateShareAudio(ShareForm& f) {
    const bool on = f.audioChk->isChecked();
    f.audioMode->setEnabled(on);
    f.audioBitrate->setEnabled(on);
    f.masterSlider->setEnabled(on);
    f.masterPct->setEnabled(on);
    const bool selected = on && f.audioMode->currentIndex() == 1;
    for (const ShareAppRow& row : f.appRows) {
        row.chk->setEnabled(selected);
        row.slider->setEnabled(selected && row.chk->isChecked());
    }
}

QWidget* buildShareSourcePage(ShareForm& f, QWidget* stack, const QJsonObject& sources) {
    auto* sourcePage = new QWidget(stack);
    sourcePage->setObjectName(QStringLiteral("relaiShareSourcePage"));
    auto* sourceLay = new QVBoxLayout(sourcePage);
    sourceLay->setContentsMargins(0, 0, 0, 0);
    sourceLay->setSpacing(10);

    // Etape 1 : nom, curseur et selection de la source.
    auto* topRow = new QHBoxLayout();
    auto* nameLabel = new QLabel(trText("Nom du flux"), f.dlg);
    f.nameEdit = new QLineEdit(trText(kStreamDefaultName), f.dlg);
    f.nameEdit->setObjectName(QStringLiteral("relaiShareName"));
    f.nameEdit->setMaxLength(kStreamNameMaxLength);
    f.cursorChk = new QCheckBox(trText("Afficher le curseur"), f.dlg);
    f.cursorChk->setObjectName(QStringLiteral("relaiShareCursor"));
    f.cursorChk->setChecked(true);
    topRow->addWidget(nameLabel);
    topRow->addWidget(f.nameEdit, 1);
    topRow->addSpacing(12);
    topRow->addWidget(f.cursorChk);
    sourceLay->addLayout(topRow);

    auto* sourceHeader = new QHBoxLayout();
    auto* srcLabel = new QLabel(trText("Source"), f.dlg);
    auto* viewLabel = new QLabel(trText("Affichage"), f.dlg);
    f.viewMode = new QComboBox(f.dlg);
    f.viewMode->setObjectName(QStringLiteral("relaiSourceViewMode"));
    f.viewMode->addItem(trText("Liste"), QStringLiteral("list"));
    f.viewMode->addItem(trText("Tuiles"), QStringLiteral("tiles"));
    sourceHeader->addWidget(srcLabel);
    sourceHeader->addStretch(1);
    sourceHeader->addWidget(viewLabel);
    sourceHeader->addWidget(f.viewMode);
    sourceLay->addLayout(sourceHeader);

    f.srcTabs = new QTabWidget(f.dlg);
    f.srcTabs->setObjectName(QStringLiteral("relaiSourceTabs"));
    f.srcTabs->setMinimumHeight(300);
    f.screensList = new SourceListWidget(QStringLiteral("screen"), f.srcTabs);
    f.screensList->setObjectName(QStringLiteral("relaiSourceScreens"));
    f.windowsList = new SourceListWidget(QStringLiteral("window"), f.srcTabs);
    f.windowsList->setObjectName(QStringLiteral("relaiSourceWindows"));
    f.camerasList = new SourceListWidget(QStringLiteral("camera"), f.srcTabs);
    f.camerasList->setObjectName(QStringLiteral("relaiSourceCameras"));

    f.screensList->addSourceItem(trText("Ecran entier (tous les moniteurs)"), QStringLiteral("screen"),
                                 QVariantMap{{QLatin1String(qt_contract::kKind), QStringLiteral("screen")}});
    for (const QJsonValue& v : sources.value(QLatin1String(qt_contract::kMonitors)).toArray()) {
        const QJsonObject mon = v.toObject();
        const QJsonObject src = mon.value(QLatin1String(qt_contract::kSource)).toObject();
        const QRect rect(src[QLatin1String(qt_contract::kLeft)].toInt(), src[QLatin1String(qt_contract::kTop)].toInt(),
                         src[QLatin1String(qt_contract::kWidth)].toInt(),
                         src[QLatin1String(qt_contract::kHeight)].toInt());
        f.screensList->addSourceItem(mon.value(QLatin1String(qt_contract::kLabel)).toString(),
                                     QStringLiteral("monitor"), src.toVariantMap(), rect);
    }
    for (const QJsonValue& v : sources.value(QLatin1String(qt_contract::kWindows)).toArray()) {
        const QString title = v.toString();
        if (title.isEmpty())
            continue;
        f.windowsList->addSourceItem(trText("Fenetre : ") + title, QStringLiteral("window"),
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
        f.camerasList->addSourceItem(name, QStringLiteral("camera"),
                                     QVariantMap{{QLatin1String(qt_contract::kKind), QStringLiteral("camera")},
                                                 {QLatin1String(qt_contract::kName), name}});
    }
    if (!hasCameras)
        f.camerasList->addPlaceholderItem(trText("Aucune camera detectee (capture camera non disponible)"));
    if (f.screensList->count() > 0)
        f.screensList->setCurrentRow(0);
    if (f.windowsList->count() > 0)
        f.windowsList->setCurrentRow(0);
    f.srcTabs->addTab(f.screensList, trText("\u00c9crans"));
    f.srcTabs->addTab(f.windowsList, trText("Fen\u00eatres"));
    f.srcTabs->addTab(f.camerasList, trText("Cam\u00e9ra"));
    QObject::connect(f.viewMode, QOverload<int>::of(&QComboBox::currentIndexChanged), f.dlg, [&f](int) {
        const bool tiles = f.viewMode->currentData().toString() == QLatin1String("tiles");
        f.screensList->setTileMode(tiles);
        f.windowsList->setTileMode(tiles);
        f.camerasList->setTileMode(tiles);
    });
    f.viewMode->setCurrentIndex(f.viewMode->findData(QStringLiteral("tiles")));
    f.screensList->schedulePreviews();
    f.windowsList->schedulePreviews();
    f.camerasList->schedulePreviews();
    sourceLay->addWidget(f.srcTabs, 1);

    auto* sourceBtnRow = new QHBoxLayout();
    f.closeBtn = new QPushButton(trText("Fermer"), sourcePage);
    f.nextBtn = new QPushButton(trText("Suivant"), sourcePage);
    f.nextBtn->setObjectName(QStringLiteral("relaiShareNext"));
    f.nextBtn->setDefault(true);
    sourceBtnRow->addStretch(1);
    sourceBtnRow->addWidget(f.closeBtn);
    sourceBtnRow->addWidget(f.nextBtn);
    sourceLay->addLayout(sourceBtnRow);
    return sourcePage;
}

void buildShareVideoSection(ShareForm& f, QVBoxLayout* settingsLay, const QJsonObject& state,
                            const QJsonObject& sources) {
    // Parametres video (etape 2)
    auto* grid = new QGridLayout();
    grid->setHorizontalSpacing(10);
    grid->setVerticalSpacing(8);

    f.resolution = new QComboBox(f.dlg);
    f.resolution->setObjectName(QStringLiteral("relaiShareResolution"));
    for (const StreamTextOption& opt : kStreamResolutionOptions)
        f.resolution->addItem(trText(opt.label), QString::fromLatin1(opt.value));
    f.resolution->setCurrentIndex(f.resolution->findData(QString::fromLatin1(kStreamDefaultResolution)));
    f.fps = new QComboBox(f.dlg);
    f.fps->setObjectName(QStringLiteral("relaiShareFps"));
    for (const StreamIntOption& opt : kStreamFpsOptions)
        f.fps->addItem(QString::fromLatin1(opt.label), opt.value);
    f.fps->setCurrentIndex(f.fps->findData(kStreamDefaultFps));
    f.codec = new QComboBox(f.dlg);
    f.codec->setObjectName(QStringLiteral("relaiShareCodec"));
    for (const StreamTextOption& opt : kStreamCodecOptions)
        f.codec->addItem(trText(opt.label), QString::fromLatin1(opt.value));
    f.codec->setCurrentIndex(f.codec->findData(QString::fromLatin1(kStreamDefaultCodec)));
    streamPopulateFpsCombo(f.fps, f.codec->currentData().toString(), f.fps->currentData().toInt());
    f.hwChk = new QCheckBox(trText("Encodage materiel (GPU)"), f.dlg);
    f.hwChk->setObjectName(QStringLiteral("relaiShareHardware"));
    f.debugChk = new QCheckBox(trText("Logging"), f.dlg);
    f.debugChk->setObjectName(QStringLiteral("relaiShareDebug"));
    f.debugChk->setToolTip(
        trText("D\u00e9sactiv\u00e9 : journalise seulement les lignes INFO et ERREUR. Activ\u00e9 : ajoute les WARN, "
               "DEBUG et toutes les lignes rx/tx."));

    f.bitrate = new QSpinBox(f.dlg);
    f.bitrate->setObjectName(QStringLiteral("relaiShareBitrate"));
    f.bitrate->setRange(kStreamBitrateMinKbps, kStreamBitrateMaxKbps);
    f.bitrate->setSingleStep(kStreamBitrateStepKbps);
    f.bitrate->setValue(kStreamDefaultBitrateKbps);
    f.audioBitrate = new QComboBox(f.dlg);
    f.audioBitrate->setObjectName(QStringLiteral("relaiShareAudioBitrate"));
    for (const StreamIntOption& opt : kStreamAudioBitrateOptions)
        f.audioBitrate->addItem(QString::fromLatin1(opt.label), opt.value);
    f.audioBitrate->setCurrentIndex(f.audioBitrate->findData(kStreamDefaultAudioBitrateKbps));
    f.privacy = new QComboBox(f.dlg);
    f.privacy->setObjectName(QStringLiteral("relaiSharePrivacy"));
    for (const StreamIntOption& opt : kStreamAccessibilityOptions)
        f.privacy->addItem(trText(opt.label), opt.value);
    auto* mode = new QComboBox(f.dlg);
    mode->addItem(trText("P2P"));
    f.viewerLimit = new QSpinBox(f.dlg);
    f.viewerLimit->setObjectName(QStringLiteral("relaiShareViewerLimit"));
    f.viewerLimit->setRange(0, kStreamViewerLimitMax);
    f.viewerLimit->setValue(0);

    // Derniers reglages utilises (config.json cote Go) : pre-remplit les
    // inputs du dialogue a l'ouverture.
    const QJsonObject last = state.value(QLatin1String(qt_contract::kLastStream)).toObject();
    if (!last.isEmpty()) {
        if (last.contains(QLatin1String(qt_contract::kName))) {
            const QString savedName = last.value(QLatin1String(qt_contract::kName)).toString();
            if (!savedName.isEmpty())
                f.nameEdit->setText(savedName);
        }
        if (last.contains(QLatin1String(qt_contract::kHideCursor)))
            f.cursorChk->setChecked(!last.value(QLatin1String(qt_contract::kHideCursor)).toBool());
        if (last.contains(QLatin1String(qt_contract::kDebug)))
            f.debugChk->setChecked(last.value(QLatin1String(qt_contract::kDebug)).toBool());
        if (last.contains(QLatin1String(qt_contract::kResolution))) {
            const QString savedRes = last.value(QLatin1String(qt_contract::kResolution)).toString();
            const int ri = f.resolution->findData(savedRes);
            if (ri >= 0)
                f.resolution->setCurrentIndex(ri);
        }
        if (last.contains(QLatin1String(qt_contract::kFps))) {
            const int fi = f.fps->findData(last.value(QLatin1String(qt_contract::kFps)).toInt());
            if (fi >= 0)
                f.fps->setCurrentIndex(fi);
        }
        if (last.contains(QLatin1String(qt_contract::kVideoCodec))) {
            const int ci = f.codec->findData(last.value(QLatin1String(qt_contract::kVideoCodec)).toString());
            if (ci >= 0)
                f.codec->setCurrentIndex(ci);
        }
        if (last.contains(QLatin1String(qt_contract::kHardware)))
            f.hwChk->setChecked(last.value(QLatin1String(qt_contract::kHardware)).toBool());
        if (last.contains(QLatin1String(qt_contract::kBitrate)))
            f.bitrate->setValue(streamBitrateBpsToKbps(last.value(QLatin1String(qt_contract::kBitrate)).toInt()));
        if (last.contains(QLatin1String(qt_contract::kAudioBitrateKbps))) {
            const int ai = f.audioBitrate->findData(last.value(QLatin1String(qt_contract::kAudioBitrateKbps)).toInt());
            if (ai >= 0)
                f.audioBitrate->setCurrentIndex(ai);
        }
        if (last.contains(QLatin1String(qt_contract::kAccessibility))) {
            const int pi = f.privacy->findData(last.value(QLatin1String(qt_contract::kAccessibility)).toInt());
            if (pi >= 0)
                f.privacy->setCurrentIndex(pi);
        }
        if (last.contains(QLatin1String(qt_contract::kViewerLimit)))
            f.viewerLimit->setValue(last.value(QLatin1String(qt_contract::kViewerLimit)).toInt());
    }
    streamPopulateFpsCombo(f.fps, f.codec->currentData().toString(), f.fps->currentData().toInt());

    settingsLay->addWidget(sectionLabel(trText("Vid\u00e9o"), f.dlg));
    grid->addWidget(fieldBox(trText("R\u00e9solution"), f.resolution, f.dlg), 0, 0);
    grid->addWidget(fieldBox(trText("FPS"), f.fps, f.dlg), 0, 1);
    grid->addWidget(fieldBox(trText("Codec"), f.codec, f.dlg), 0, 2);
    grid->addWidget(f.hwChk, 0, 3, Qt::AlignBottom);
    grid->addWidget(fieldBox(trText("D\u00e9bit vid\u00e9o (Kbps)"), f.bitrate, f.dlg), 1, 0);
    grid->addWidget(fieldBox(trText("Confidentialit\u00e9"), f.privacy, f.dlg), 1, 1);
    grid->addWidget(fieldBox(trText("Connexion"), mode, f.dlg), 1, 2);
    grid->addWidget(fieldBox(trText("Limite spectateurs"), f.viewerLimit, f.dlg), 1, 3);
    grid->setColumnStretch(0, 1);
    grid->setColumnStretch(1, 1);
    grid->setColumnStretch(2, 1);
    grid->setColumnStretch(3, 1);
    settingsLay->addLayout(grid);

    // Verification materielle par codec : fournie par Go (sondes reelles en
    // arriere-plan, cachees par chemin ffmpeg) ; le controle est desactive et
    // decoche si le codec choisi n'a pas d'encodeur materiel verifie.
    f.hwSupport = sources.value(QLatin1String(qt_contract::kHardwareCodecs)).toObject();
    f.hwPending = sources.value(QLatin1String(qt_contract::kHardwarePending)).toBool();
    QObject::connect(f.codec, QOverload<int>::of(&QComboBox::currentIndexChanged), f.dlg, [&f](int) {
        streamPopulateFpsCombo(f.fps, f.codec->currentData().toString(), f.fps->currentData().toInt());
        updateShareHardware(f);
    });
    updateShareHardware(f);
    auto* hwTimer = new QTimer(f.dlg);
    hwTimer->setInterval(120);
    QObject::connect(hwTimer, &QTimer::timeout, f.dlg, [&f, hwTimer]() {
        const QString resp = qtCommand(QLatin1String(qt_contract::kCmdHardwareCodecs));
        const QJsonDocument doc = QJsonDocument::fromJson(resp.toUtf8());
        if (!doc.isObject())
            return;
        const QJsonObject obj = doc.object();
        f.hwSupport = obj.value(QLatin1String(qt_contract::kHardwareCodecs)).toObject();
        f.hwPending = obj.value(QLatin1String(qt_contract::kHardwarePending)).toBool(false);
        updateShareHardware(f);
        if (!f.hwPending)
            hwTimer->stop();
    });
    if (f.hwPending)
        hwTimer->start();
}

void buildShareAudioSection(ShareForm& f, QVBoxLayout* settingsLay, const QJsonObject& state,
                            const QJsonObject& sources) {
    // Audio
    settingsLay->addSpacing(12);
    settingsLay->addWidget(sectionLabel(trText("Audio"), f.dlg));
    auto* audioTop = new QHBoxLayout();
    f.audioChk = new QCheckBox(trText("Partager le son systeme"), f.dlg);
    f.audioChk->setObjectName(QStringLiteral("relaiShareAudio"));
    f.audioChk->setChecked(state.value(QLatin1String(qt_contract::kShareAudioDefault)).toBool());
    auto* audioModeLabel = new QLabel(trText("Audio des applications"), f.dlg);
    f.audioMode = new QComboBox(f.dlg);
    f.audioMode->setObjectName(QStringLiteral("relaiShareAudioMode"));
    f.audioMode->addItems({trText("Tous les sons systeme (hors TeamSpeak)"), trText("Applications selectionnees")});
    audioTop->addWidget(f.audioChk);
    audioTop->addStretch(1);
    audioTop->addWidget(audioModeLabel);
    audioTop->addWidget(f.audioMode);
    settingsLay->addLayout(audioTop);

    auto* audioBitrateRow = new QHBoxLayout();
    auto* audioBitrateLabel = new QLabel(trText("D\u00e9bit audio (Kbps)"), f.dlg);
    audioBitrateRow->addWidget(audioBitrateLabel);
    audioBitrateRow->addWidget(f.audioBitrate);
    audioBitrateRow->addStretch(1);
    settingsLay->addLayout(audioBitrateRow);

    auto* masterRow = new QHBoxLayout();
    f.masterSlider = new QSlider(Qt::Horizontal, f.dlg);
    f.masterSlider->setObjectName(QStringLiteral("relaiShareMasterVolume"));
    f.masterSlider->setRange(0, 100);
    f.masterSlider->setValue(100);
    f.masterPct = new QLabel(QStringLiteral("100%"), f.dlg);
    f.masterPct->setMinimumWidth(38);
    QObject::connect(f.masterSlider, &QSlider::valueChanged, f.masterPct,
                     [pct = f.masterPct](int v) { pct->setText(QString::number(v) + "%"); });
    masterRow->addWidget(new QLabel(trText("Volume principal"), f.dlg));
    masterRow->addWidget(f.masterSlider, 1);
    masterRow->addWidget(f.masterPct);
    settingsLay->addLayout(masterRow);

    auto* appsTitle = new QLabel(trText("Applications audio actives"), f.dlg);
    settingsLay->addWidget(appsTitle);

    auto* appsBox = new QWidget(f.dlg);
    auto* appsLay = new QVBoxLayout(appsBox);
    appsLay->setContentsMargins(0, 0, 0, 0);
    appsLay->setSpacing(4);
    const QJsonArray audioApps = sources.value(QLatin1String(qt_contract::kAudioApps)).toArray();
    for (const QJsonValue& v : audioApps) {
        if (f.appRows.size() >= 7)
            break;
        const QJsonObject app = v.toObject();
        ShareAppRow row;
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
        f.appRows.append(row);
        QObject::connect(row.chk, &QCheckBox::toggled, rowW, [row](bool on) {
            if (row.slider)
                row.slider->setEnabled(on);
        });
    }
    if (f.appRows.isEmpty()) {
        appsLay->addWidget(
            new QLabel(trText("Aucune application audio active detectee (mode systeme disponible)."), appsBox));
    }
    settingsLay->addWidget(appsBox, 1);
    settingsLay->addWidget(sectionLabel(trText("Debug"), f.dlg));
    settingsLay->addWidget(f.debugChk, 0, Qt::AlignLeft);

    QObject::connect(f.audioChk, &QCheckBox::toggled, f.dlg, [&f](bool) { updateShareAudio(f); });
    QObject::connect(f.audioMode, QOverload<int>::of(&QComboBox::currentIndexChanged), f.dlg,
                     [&f](int) { updateShareAudio(f); });
    const QJsonObject last = state.value(QLatin1String(qt_contract::kLastStream)).toObject();
    if (!last.isEmpty()) {
        if (last.contains(QLatin1String(qt_contract::kAudio)))
            f.audioChk->setChecked(last.value(QLatin1String(qt_contract::kAudio)).toBool());
        if (last.contains(QLatin1String(qt_contract::kAudioMode))) {
            const int mi =
                last.value(QLatin1String(qt_contract::kAudioMode)).toString() == QLatin1String("selected") ? 1 : 0;
            f.audioMode->setCurrentIndex(mi);
        }
        if (last.contains(QLatin1String(qt_contract::kMasterVolume)))
            f.masterSlider->setValue(last.value(QLatin1String(qt_contract::kMasterVolume)).toInt());
    }
    updateShareAudio(f);
}

void buildShareButtons(ShareForm& f, QVBoxLayout* settingsLay, QWidget* settingsPage) {
    auto* btnRow = new QHBoxLayout();
    btnRow->addStretch(1);
    f.cancelBtn = new QPushButton(trText("Annuler"), settingsPage);
    f.shareBtn = new QPushButton(trText("Lancer le stream"), settingsPage);
    f.shareBtn->setObjectName(QStringLiteral("relaiShareLaunch"));
    btnRow->addWidget(f.cancelBtn);
    btnRow->addWidget(f.shareBtn);
    settingsLay->addLayout(btnRow);
}

QJsonObject collectSharePayload(const ShareForm& f) {
    auto currentSource = [&f]() -> QJsonObject {
        auto isSelectable = [](QListWidgetItem* it) { return it && (it->flags() & Qt::ItemIsSelectable); };
        auto* active = qobject_cast<QListWidget*>(f.srcTabs->currentWidget());
        if (active && isSelectable(active->currentItem())) {
            return QJsonObject::fromVariantMap(active->currentItem()->data(Qt::UserRole + 1).toMap());
        }
        for (QListWidget* list : {f.screensList, f.windowsList, f.camerasList}) {
            if (isSelectable(list->currentItem())) {
                return QJsonObject::fromVariantMap(list->currentItem()->data(Qt::UserRole + 1).toMap());
            }
        }
        return QJsonObject{{QLatin1String(qt_contract::kKind), QStringLiteral("screen")}};
    };
    QJsonObject source = currentSource();
    if (source.value(QLatin1String(qt_contract::kKind)).toString().isEmpty())
        source[QLatin1String(qt_contract::kKind)] = QStringLiteral("screen");
    source[QLatin1String(qt_contract::kHideCursor)] = !f.cursorChk->isChecked();

    QJsonObject p;
    p[QLatin1String(qt_contract::kName)] = f.nameEdit->text().trimmed();
    p[QLatin1String(qt_contract::kSource)] = source;
    p[QLatin1String(qt_contract::kResolution)] = f.resolution->currentData().toString();
    p[QLatin1String(qt_contract::kFps)] = f.fps->currentData().toInt();
    p[QLatin1String(qt_contract::kVideoCodec)] = f.codec->currentData().toString();
    p[QLatin1String(qt_contract::kHardware)] = f.hwChk->isChecked();
    p[QLatin1String(qt_contract::kBitrate)] = streamBitrateKbpsToBps(f.bitrate->value());
    p[QLatin1String(qt_contract::kAudioBitrateKbps)] = f.audioBitrate->currentData().toInt();
    p[QLatin1String(qt_contract::kAccessibility)] = f.privacy->currentData().toInt();
    p[QLatin1String(qt_contract::kViewerLimit)] = f.viewerLimit->value();
    p[QLatin1String(qt_contract::kAudio)] = f.audioChk->isChecked();
    p[QLatin1String(qt_contract::kAudioMode)] =
        f.audioMode->currentIndex() == 1 ? QStringLiteral("selected") : QStringLiteral("all");
    p[QLatin1String(qt_contract::kMasterVolume)] = f.masterSlider->value();
    p[QLatin1String(qt_contract::kDebug)] = f.debugChk->isChecked();
    QJsonArray apps;
    for (const ShareAppRow& row : f.appRows) {
        if (!row.chk->isChecked())
            continue;
        QJsonObject a;
        a[QLatin1String(qt_contract::kPid)] = static_cast<double>(row.pid);
        a[QLatin1String(qt_contract::kName)] = row.name;
        a[QLatin1String(qt_contract::kVolume)] = row.slider->value();
        apps.append(a);
    }
    p[QLatin1String(qt_contract::kAudioApps)] = apps;
    return p;
}

void connectShareActions(ShareForm& f, QJsonObject* outPayload) {
    QObject::connect(f.closeBtn, &QPushButton::clicked, f.dlg, &QDialog::reject);
    QObject::connect(f.cancelBtn, &QPushButton::clicked, f.dlg, &QDialog::reject);
    QObject::connect(f.nextBtn, &QPushButton::clicked, f.dlg,
                     [stack = f.stack, nextBtn = f.nextBtn, shareBtn = f.shareBtn]() {
                         stack->setCurrentIndex(1);
                         nextBtn->setDefault(false);
                         shareBtn->setDefault(true);
                         shareBtn->setFocus();
                     });
    QObject::connect(f.shareBtn, &QPushButton::clicked, f.dlg, [&f, outPayload]() {
        if (!outPayload) {
            f.dlg->accept();
            return;
        }
        *outPayload = collectSharePayload(f);
        f.dlg->accept();
    });
    for (QListWidget* list : {f.screensList, f.windowsList, f.camerasList}) {
        QObject::connect(list, &QListWidget::itemDoubleClicked, f.dlg,
                         [nextBtn = f.nextBtn](QListWidgetItem*) { nextBtn->click(); });
    }
}

QWidget* buildShareSettingsPage(ShareForm& f, QWidget* stack, const QJsonObject& state, const QJsonObject& sources) {
    auto* settingsPage = new QWidget(stack);
    settingsPage->setObjectName(QStringLiteral("relaiShareSettingsPage"));
    auto* settingsLay = new QVBoxLayout(settingsPage);
    settingsLay->setContentsMargins(0, 0, 0, 0);
    settingsLay->setSpacing(10);
    buildShareVideoSection(f, settingsLay, state, sources);
    buildShareAudioSection(f, settingsLay, state, sources);
    buildShareButtons(f, settingsLay, settingsPage);
    return settingsPage;
}

} // namespace

bool runShareDialog(QWidget* parent, const QJsonObject& state, const QJsonObject& sources, QJsonObject* outPayload) {
    ShareForm f;
    QDialog dlg(parent);
    f.dlg = &dlg;
    dlg.setWindowTitle(trText("Relai - Partager"));
    dlg.setModal(true);
    dlg.resize(820, 640);

    auto* root = new QVBoxLayout(&dlg);
    root->setContentsMargins(18, 16, 18, 16);
    root->setSpacing(10);

    auto* stack = new QStackedWidget(&dlg);
    stack->setObjectName(QStringLiteral("relaiShareStack"));
    root->addWidget(stack, 1);

    f.stack = stack;
    QWidget* sourcePage = buildShareSourcePage(f, stack, sources);
    QWidget* settingsPage = buildShareSettingsPage(f, stack, state, sources);
    stack->addWidget(sourcePage);
    stack->addWidget(settingsPage);
    connectShareActions(f, outPayload);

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
