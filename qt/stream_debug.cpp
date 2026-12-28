#include "stream_page.h"
#include "qt_contract_generated.h"
#include "i18n.h"

#include <QApplication>
#include <QClipboard>
#include <QDateTime>
#include <QFile>
#include <QFont>
#include <QHBoxLayout>
#include <QLabel>
#include <QPlainTextEdit>
#include <QPushButton>
#include <QScrollBar>
#include <QTextCursor>
#include <QVBoxLayout>

#include "qt_shared.h"

namespace {
constexpr qint64 kDebugLogTailBytes = 128 * 1024;
constexpr int kDebugLogMaxLinesPerRefresh = 400;

bool debugLogLineTimestampMs(const QString& line, qint64* outMs) {
    if (!line.startsWith(QLatin1String("time=")))
        return false;
    int end = 5;
    while (end < line.size() && line.at(end) != QLatin1Char(' ') && line.at(end) != QLatin1Char('\t'))
        ++end;
    if (end == 5)
        return false;
    QString token = line.mid(5, end - 5);
    const int dot = token.indexOf(QLatin1Char('.'));
    if (dot >= 0) {
        int fracEnd = dot + 1;
        while (fracEnd < token.size() && token.at(fracEnd).isDigit())
            ++fracEnd;
        if (fracEnd - (dot + 1) > 3)
            token = token.left(dot + 4) + token.mid(fracEnd);
    }
    QDateTime dt = QDateTime::fromString(token, Qt::ISODateWithMs);
    if (!dt.isValid())
        dt = QDateTime::fromString(token, Qt::ISODate);
    if (!dt.isValid())
        return false;
    *outMs = dt.toMSecsSinceEpoch();
    return true;
}

bool debugLogLineVisible(const QString& line, bool verbose, qint64 startedAtMs) {
    if (startedAtMs <= 0)
        return false;
    qint64 lineMs = 0;
    if (!debugLogLineTimestampMs(line, &lineMs) || lineMs < startedAtMs)
        return false;
    if (verbose)
        return true;
    const int idx = line.indexOf(QStringLiteral("level="));
    if (idx < 0)
        return true; // anciennes lignes sans niveau (format libre) conservees
    int end = idx + 6;
    while (end < line.size() && line.at(end) != QLatin1Char(' ') && line.at(end) != QLatin1Char('\t'))
        ++end;
    const QString level = line.mid(idx + 6, end - idx - 6);
    return level == QStringLiteral("INFO") || level == QStringLiteral("ERROR");
}
} // namespace

QWidget* StreamPageUi::buildMyStreamDebugTab(QWidget* parent) {
    auto* tab = new QWidget(parent);
    tab->setObjectName(QStringLiteral("relaiMyStreamDebugPage"));
    auto* lay = new QVBoxLayout(tab);
    lay->setContentsMargins(12, 12, 12, 12);
    lay->setSpacing(8);

    auto* header = new QHBoxLayout();
    auto* title = new QLabel(trText("Journal du plugin (plugin.log)"), tab);
    title->setObjectName(QStringLiteral("relaiStreamMuted"));
    auto* copyBtn = new QPushButton(trText("Copier"), tab);
    copyBtn->setObjectName(QStringLiteral("relaiMyStreamDebugCopy"));
    copyBtn->setCursor(Qt::PointingHandCursor);
    header->addWidget(title);
    header->addStretch(1);
    header->addWidget(copyBtn);
    lay->addLayout(header);

    myStreamDebugLog_ = new QPlainTextEdit(tab);
    myStreamDebugLog_->setObjectName(QStringLiteral("relaiMyStreamDebugLog"));
    myStreamDebugLog_->setReadOnly(true);
    myStreamDebugLog_->setMaximumBlockCount(2000);
    myStreamDebugLog_->setLineWrapMode(QPlainTextEdit::NoWrap);
    myStreamDebugLog_->setPlaceholderText(trText("Aucun journal pour le moment."));
    QFont mono(QString::fromLatin1("Consolas"));
    mono.setStyleHint(QFont::Monospace);
    mono.setPointSize(9);
    myStreamDebugLog_->setFont(mono);
    const QColor bg = mixColor(theme_.content, QColor(Qt::black), 0.22);
    myStreamDebugLog_->setStyleSheet(
        QStringLiteral("QPlainTextEdit { background: %1; color: %2; border: 1px solid %3;"
                       " border-radius: 3px; padding: 6px; selection-background-color: %4; }")
            .arg(bg.name(), theme_.text.name(), theme_.border.name(), theme_.accent.name()));
    lay->addWidget(myStreamDebugLog_, 1);

    if (!myStreamDebugTimer_) {
        myStreamDebugTimer_ = new QTimer(this);
        myStreamDebugTimer_->setInterval(500);
        connect(myStreamDebugTimer_, &QTimer::timeout, this, [this]() { refreshMyStreamDebugLog(); });
    }
    connect(copyBtn, &QPushButton::clicked, this, [this]() {
        if (myStreamDebugLog_ && QApplication::clipboard())
            QApplication::clipboard()->setText(myStreamDebugLog_->toPlainText());
    });
    return tab;
}

void StreamPageUi::startMyStreamDebugLog() {
    if (!myStreamDebugTimer_)
        return;
    if (!myStreamDebugTimer_->isActive()) {
        myStreamDebugTimer_->start();
        refreshMyStreamDebugLog();
    }
}

void StreamPageUi::stopMyStreamDebugLog() {
    if (myStreamDebugTimer_)
        myStreamDebugTimer_->stop();
    myStreamDebugReady_ = false;
}

void StreamPageUi::refreshMyStreamDebugLog() {
    if (!myStreamDebugLog_)
        return;
    const QString dir = qtDataDir();
    if (dir.isEmpty()) {
        myStreamDebugLog_->setPlaceholderText(trText("Journal indisponible."));
        return;
    }
    const QString path = dir + QStringLiteral("/plugin.log");
    QFile f(path);
    if (!f.open(QIODevice::ReadOnly)) {
        myStreamDebugLog_->setPlaceholderText(trText("Aucun journal pour le moment (") + path + QStringLiteral(")."));
        return;
    }
    const qint64 size = f.size();
    const bool verbose = state_.value(QLatin1String(qt_contract::kPublishDebug)).toBool(false);
    const qint64 startedAtMs =
        static_cast<qint64>(state_.value(QLatin1String(qt_contract::kPublishStartedAt)).toDouble());
    if (!myStreamDebugReady_ || verbose != myStreamDebugFilterVerbose_ ||
        startedAtMs != myStreamDebugFilterStartedAt_) {
        myStreamDebugFilterVerbose_ = verbose;
        myStreamDebugFilterStartedAt_ = startedAtMs;
        myStreamDebugLog_->clear();
        myStreamDebugOffset_ = 0;
        myStreamDebugReady_ = true;
        if (size > kDebugLogTailBytes) {
            f.seek(size - kDebugLogTailBytes);
            if (!f.atEnd())
                f.readLine();
            myStreamDebugOffset_ = f.pos();
        }
    }
    if (size <= myStreamDebugOffset_)
        return;
    f.seek(myStreamDebugOffset_);
    QScrollBar* sb = myStreamDebugLog_->verticalScrollBar();
    const bool follow = !sb || sb->value() >= sb->maximum() - 4;
    QString batch;
    int lines = 0;
    while (!f.atEnd() && lines < kDebugLogMaxLinesPerRefresh) {
        const qint64 pos = f.pos();
        QByteArray line = f.readLine();
        if (line.isEmpty())
            break;
        if (!line.endsWith('\n') && f.pos() >= size) {
            f.seek(pos);
            break;
        }
        while (line.endsWith('\n') || line.endsWith('\r'))
            line.chop(1);
        ++lines;
        const QString text = QString::fromUtf8(line);
        if (!debugLogLineVisible(text, verbose, startedAtMs))
            continue;
        batch += text + QLatin1Char('\n');
    }
    myStreamDebugOffset_ = f.pos();
    if (batch.isEmpty())
        return;
    QTextCursor cur(myStreamDebugLog_->document());
    cur.movePosition(QTextCursor::End);
    cur.insertText(batch);
    if (follow) {
        sb = myStreamDebugLog_->verticalScrollBar();
        if (sb)
            sb->setValue(sb->maximum());
    }
}
