#include "i18n.h"

#include <QCoreApplication>
#include <QDir>
#include <QFile>
#include <QHash>
#include <QJsonDocument>
#include <QJsonObject>
#include <QRegularExpression>
#include <QSqlDatabase>
#include <QSqlQuery>
#include <QVariant>

#include <windows.h>

namespace i18n {
namespace {

struct Bundle {
    QString name;
    QHash<QString, QString> messages;
};

QHash<QString, Bundle>& bundleCache() {
    static QHash<QString, Bundle> cache;
    return cache;
}

QString s_preference = QStringLiteral("auto");
QString s_active = QStringLiteral("en");
QString s_teamSpeakLanguage;
bool s_loaded = false;
bool s_teamSpeakDetected = false;

QString bundlePath(const QString& code) {
    return QStringLiteral(":/i18n/") + code + QStringLiteral(".json");
}

const Bundle* loadBundle(const QString& code) {
    auto& cache = bundleCache();
    const auto it = cache.constFind(code);
    if (it != cache.constEnd())
        return &it.value();
    QFile file(bundlePath(code));
    if (!file.open(QIODevice::ReadOnly))
        return nullptr;
    const QJsonDocument doc = QJsonDocument::fromJson(file.readAll());
    if (!doc.isObject())
        return nullptr;
    const QJsonObject obj = doc.object();
    Bundle bundle;
    bundle.name = obj[QStringLiteral("name")].toString(code.toUpper());
    const QJsonObject messages = obj[QStringLiteral("messages")].toObject();
    for (auto itMsg = messages.constBegin(); itMsg != messages.constEnd(); ++itMsg)
        bundle.messages.insert(itMsg.key(), itMsg.value().toString());
    return &cache.insert(code, bundle).value();
}

void ensureLoaded() {
    if (s_loaded)
        return;
    s_loaded = true;
    if (s_preference == QStringLiteral("auto") && !s_teamSpeakDetected) {
        s_teamSpeakDetected = true;
        s_teamSpeakLanguage = detectTeamSpeakLanguage();
    }
    s_active = resolveLanguage(s_preference, s_teamSpeakLanguage);
}

QString languageNameToCode(const QString& lowered) {
    if (lowered == QStringLiteral("english"))
        return QStringLiteral("en");
    if (lowered == QStringLiteral("french") || lowered == QStringLiteral("francais") ||
        lowered == QStringLiteral("fran\xC3\xA7"
                                  "ais"))
        return QStringLiteral("fr");
    if (lowered == QStringLiteral("german") || lowered == QStringLiteral("deutsch"))
        return QStringLiteral("de");
    if (lowered == QStringLiteral("spanish") || lowered == QStringLiteral("espa\xC3\xB1"
                                                                          "ol"))
        return QStringLiteral("es");
    if (lowered == QStringLiteral("portuguese"))
        return QStringLiteral("pt");
    if (lowered == QStringLiteral("japanese"))
        return QStringLiteral("ja");
    if (lowered == QStringLiteral("polish"))
        return QStringLiteral("pl");
    if (lowered == QStringLiteral("russian") ||
        lowered == QStringLiteral("\xD1\x80\xD1\x83\xD1\x81\xD1\x81\xD0\xBA\xD0\xB8\xD0\xB9"))
        return QStringLiteral("ru");
    if (lowered == QStringLiteral("chinese") || lowered == QStringLiteral("mandarin") ||
        lowered == QStringLiteral("zhongwen") || lowered == QStringLiteral("\xE4\xB8\xAD\xE6\x96\x87") ||
        lowered == QStringLiteral("\xE7\xAE\x80\xE4\xBD\x93\xE4\xB8\xAD\xE6\x96\x87"))
        return QStringLiteral("zh");
    return QString();
}

QString codeFromSettingText(const QString& raw) {
    const QString trimmed = raw.trimmed();
    if (trimmed.isEmpty())
        return QString();
    const QString lowered = trimmed.toLower();
    if (lowered == QStringLiteral("system default") || lowered == QStringLiteral("system") ||
        lowered == QStringLiteral("auto") || lowered == QStringLiteral("automatic") ||
        lowered == QStringLiteral("default"))
        return QString();
    static const QRegularExpression lagos(QStringLiteral("lagos_([a-z]{2})\\.qm"));
    const QRegularExpressionMatch m = lagos.match(lowered);
    if (m.hasMatch())
        return m.captured(1);
    const QString mapped = languageNameToCode(lowered);
    if (!mapped.isEmpty())
        return mapped;
    const QString code = normalizeCode(lowered);
    return code == QStringLiteral("auto") ? QString() : code;
}

QString querySingleValue(QSqlDatabase& db, const QString& sql, const QString& bind = QString()) {
    QSqlQuery query(db);
    if (bind.isEmpty()) {
        if (!query.exec(sql) || !query.next())
            return QString();
        return query.value(0).toString();
    }
    if (!query.prepare(sql))
        return QString();
    query.addBindValue(bind);
    if (!query.exec() || !query.next())
        return QString();
    return query.value(0).toString();
}

} // namespace

QString normalizeCode(const QString& raw) {
    QString v = raw.trimmed().toLower();
    if (v.isEmpty() || v == QStringLiteral("auto") || v == QStringLiteral("system") ||
        v == QStringLiteral("automatic") || v == QStringLiteral("default"))
        return QStringLiteral("auto");
    const int sep = v.indexOf(QRegularExpression(QStringLiteral("[-_]")));
    if (sep > 0)
        v = v.left(sep);
    if (v.size() < 2 || v.size() > 3)
        return QStringLiteral("auto");
    for (const QChar ch : v) {
        if (ch < QLatin1Char('a') || ch > QLatin1Char('z'))
            return QStringLiteral("auto");
    }
    return v;
}

bool hasBundle(const QString& code) {
    const QString normalized = normalizeCode(code);
    if (normalized == QStringLiteral("auto"))
        return false;
    return loadBundle(normalized) != nullptr;
}

QStringList availablePacks() {
    QStringList codes;
    const QStringList entries =
        QDir(QStringLiteral(":/i18n")).entryList(QStringList() << QStringLiteral("*.json"), QDir::Files);
    for (const QString& entry : entries) {
        const QString code = normalizeCode(entry.left(entry.size() - 5));
        if (code != QStringLiteral("auto") && !codes.contains(code) && hasBundle(code))
            codes.append(code);
    }
    if (codes.isEmpty())
        codes = QStringList{QStringLiteral("fr"), QStringLiteral("en")};
    codes.sort();
    if (codes.removeOne(QStringLiteral("fr")))
        codes.prepend(QStringLiteral("fr"));
    if (codes.removeOne(QStringLiteral("en")) && codes.size() > 0)
        codes.insert(1, QStringLiteral("en"));
    return codes;
}

QString packDisplayName(const QString& code) {
    const QString normalized = normalizeCode(code);
    if (const Bundle* bundle = loadBundle(normalized); bundle && !bundle->name.isEmpty())
        return bundle->name;
    return normalized.toUpper();
}

QString resolveLanguage(const QString& pref, const QString& ts3Code) {
    const QString wanted = normalizeCode(pref);
    if (wanted != QStringLiteral("auto"))
        return hasBundle(wanted) ? wanted : QStringLiteral("en");
    const QString ts3 = normalizeCode(ts3Code);
    if (ts3 != QStringLiteral("auto") && hasBundle(ts3))
        return ts3;
    return QStringLiteral("en");
}

QString detectSystemLanguage() {
    wchar_t locale[LOCALE_NAME_MAX_LENGTH] = {0};
    if (GetUserDefaultLocaleName(locale, LOCALE_NAME_MAX_LENGTH) > 0) {
        const QString name = QString::fromWCharArray(locale).toLower();
        const QString code = normalizeCode(name);
        if (code != QStringLiteral("auto"))
            return code;
    }
    const LANGID lang = GetUserDefaultUILanguage();
    switch (PRIMARYLANGID(lang)) {
    case LANG_FRENCH:
        return QStringLiteral("fr");
    case LANG_ENGLISH:
        return QStringLiteral("en");
    case LANG_SPANISH:
        return QStringLiteral("es");
    case LANG_RUSSIAN:
        return QStringLiteral("ru");
    case LANG_CHINESE:
        return QStringLiteral("zh");
    default:
        return QString();
    }
}

QString detectTeamSpeakLanguageFromDb(const QString& dbPath) {
    if (!QFile::exists(dbPath))
        return QString();
    const QString connectionName = QStringLiteral("relai_i18n_ts3");
    {
        QSqlDatabase db = QSqlDatabase::addDatabase(QStringLiteral("QSQLITE"), connectionName);
        db.setDatabaseName(dbPath);
        db.setConnectOptions(QStringLiteral("QSQLITE_OPEN_READONLY"));
        if (db.open()) {
            const QString setting =
                querySingleValue(db, QStringLiteral("SELECT value FROM Application WHERE key='Language'"));
            if (!setting.isEmpty() && setting.compare(QStringLiteral("System Default"), Qt::CaseInsensitive) != 0) {
                QString code = codeFromSettingText(setting);
                if (code.isEmpty()) {
                    // Certaines versions stockent la cle d'addon : relire son info=lagos_xx.qm.
                    const QString addon =
                        querySingleValue(db, QStringLiteral("SELECT value FROM Addons WHERE key=?"), setting);
                    if (!addon.isEmpty())
                        code = codeFromSettingText(addon.section(QStringLiteral("info="), 1).section('\n', 0, 0));
                }
                if (!code.isEmpty()) {
                    db.close();
                    db = QSqlDatabase();
                    QSqlDatabase::removeDatabase(connectionName);
                    return code;
                }
            }
        }
        db.close();
        db = QSqlDatabase();
    }
    QSqlDatabase::removeDatabase(connectionName);
    return QString();
}

QString detectTeamSpeakLanguage() {
    const QString overrideDb = qEnvironmentVariable("RELAI_TS3_SETTINGS_DB");
    QString dbPath = overrideDb;
    if (dbPath.isEmpty()) {
        const QString appData = qEnvironmentVariable("APPDATA");
        if (!appData.isEmpty())
            dbPath = appData + QStringLiteral("/TS3Client/settings.db");
    }
    if (!dbPath.isEmpty() && QCoreApplication::instance()) {
        const QString pack = detectTeamSpeakLanguageFromDb(dbPath);
        if (!pack.isEmpty())
            return pack;
    }
    return detectSystemLanguage();
}

void setPreference(const QString& preferenceValue) {
    const QString normalized = normalizeCode(preferenceValue);
    if (s_loaded && normalized == s_preference)
        return;
    s_preference = normalized;
    if (s_preference == QStringLiteral("auto")) {
        if (!s_teamSpeakDetected) {
            s_teamSpeakDetected = true;
            s_teamSpeakLanguage = detectTeamSpeakLanguage();
        }
    }
    s_active = resolveLanguage(s_preference, s_teamSpeakLanguage);
    if (QCoreApplication::instance())
        loadBundle(s_active);
    s_loaded = true;
}

QString preference() {
    return s_preference;
}

QString activeLanguage() {
    ensureLoaded();
    return s_active;
}

QString teamSpeakLanguage() {
    if (!s_teamSpeakDetected) {
        s_teamSpeakDetected = true;
        s_teamSpeakLanguage = detectTeamSpeakLanguage();
    }
    return s_teamSpeakLanguage;
}

QString text(const char* source) {
    if (!source)
        return QString();
    return text(QString::fromUtf8(source));
}

QString text(const QString& source) {
    ensureLoaded();
    if (const Bundle* bundle = loadBundle(s_active)) {
        const auto it = bundle->messages.constFind(source);
        if (it != bundle->messages.constEnd())
            return it.value();
    }
    return source;
}

QString statusText(const QString& status) {
    if (status.isEmpty())
        return status;
    const QString translated = text(status);
    if (translated != status)
        return translated;
    for (const char* prefix : {"Erreur : ", "Echec : "}) {
        const QString src = QString::fromUtf8(prefix);
        if (status.startsWith(src))
            return text(src) + status.mid(src.size());
    }
    return status;
}

QString requestLabel(const QString& label) {
    static const QString suffixReason = QStringLiteral(" demande a voir : ");
    static const QString suffix = QStringLiteral(" demande a voir");
    const int reasonIdx = label.indexOf(suffixReason);
    if (reasonIdx >= 0)
        return label.left(reasonIdx) + text(suffixReason) + label.mid(reasonIdx + suffixReason.size());
    if (label.endsWith(suffix))
        return label.left(label.size() - suffix.size()) + text(suffix);
    return label;
}

} // namespace i18n
