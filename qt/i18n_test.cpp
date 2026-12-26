#include "i18n.h"

#include <QCoreApplication>
#include <QDir>
#include <QFile>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QSqlDatabase>
#include <QSqlQuery>
#include <QStringList>
#include <QTemporaryDir>

#include <cstdio>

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

void createSettingsDb(const QString& path, const QString& language, const QString& addonKey,
                      const QString& addonValue) {
    QFile::remove(path);
    {
        QSqlDatabase db = QSqlDatabase::addDatabase(QStringLiteral("QSQLITE"), QStringLiteral("i18n_test_setup"));
        db.setDatabaseName(path);
        if (!db.open()) {
            check(false, "creation settings.db de test");
            return;
        }
        QSqlQuery query(db);
        query.exec(QStringLiteral("CREATE TABLE Application (timestamp INTEGER, key TEXT, value TEXT)"));
        query.exec(QStringLiteral("CREATE TABLE Addons (timestamp INTEGER, key TEXT, value TEXT)"));
        if (!language.isEmpty()) {
            query.prepare(QStringLiteral("INSERT INTO Application (timestamp, key, value) VALUES (0, 'Language', ?)"));
            query.addBindValue(language);
            query.exec();
        }
        if (!addonKey.isEmpty()) {
            query.prepare(QStringLiteral("INSERT INTO Addons (timestamp, key, value) VALUES (0, ?, ?)"));
            query.addBindValue(addonKey);
            query.addBindValue(addonValue);
            query.exec();
        }
        db.close();
    }
    QSqlDatabase::removeDatabase(QStringLiteral("i18n_test_setup"));
}

QStringList bundleKeys(const QString& resource) {
    QFile file(resource);
    if (!file.open(QIODevice::ReadOnly))
        return {};
    const QJsonObject obj = QJsonDocument::fromJson(file.readAll()).object();
    return obj[QStringLiteral("messages")].toObject().keys();
}

// Comparaison manuelle : QList::operator== de Qt 5.15.2 reference stdext,
// absent des STL recentes (MSVC 19.52 / Visual Studio 2026).
bool sameStrings(const QStringList& left, const QStringList& right) {
    if (left.size() != right.size())
        return false;
    for (int i = 0; i < left.size(); ++i) {
        if (left.at(i) != right.at(i))
            return false;
    }
    return true;
}

} // namespace

int main(int argc, char** argv) {
    QCoreApplication app(argc, argv);

    const QStringList frKeys = bundleKeys(QStringLiteral(":/i18n/fr.json"));
    QStringList frSorted = frKeys;
    frSorted.sort();
    check(!frSorted.isEmpty(), "bundle FR non vide");
    for (const QString& code :
         {QStringLiteral("en"), QStringLiteral("es"), QStringLiteral("zh"), QStringLiteral("ru")}) {
        QStringList keys = bundleKeys(QStringLiteral(":/i18n/") + code + QStringLiteral(".json"));
        keys.sort();
        check(sameStrings(frSorted, keys), "bundle complet et aligne sur FR");
    }

    check(i18n::hasBundle(QStringLiteral("fr")) && i18n::hasBundle(QStringLiteral("en")) &&
              i18n::hasBundle(QStringLiteral("es")) && i18n::hasBundle(QStringLiteral("zh")) &&
              i18n::hasBundle(QStringLiteral("ru")) && !i18n::hasBundle(QStringLiteral("de")),
          "packs FR/EN/ES/ZH/RU disponibles, DE absent");
    const QStringList packs = i18n::availablePacks();
    const QStringList expectedPacks{QStringLiteral("fr"), QStringLiteral("en"), QStringLiteral("es"),
                                    QStringLiteral("ru"), QStringLiteral("zh")};
    check(sameStrings(packs, expectedPacks), "availablePacks liste FR, EN, ES, RU, ZH");
    check(i18n::packDisplayName(QStringLiteral("fr")) == QString::fromUtf8("Français") &&
              i18n::packDisplayName(QStringLiteral("en")) == QStringLiteral("English") &&
              i18n::packDisplayName(QStringLiteral("es")) == QString::fromUtf8("Español") &&
              i18n::packDisplayName(QStringLiteral("ru")) == QString::fromUtf8("Русский") &&
              i18n::packDisplayName(QStringLiteral("zh")) == QString::fromUtf8("简体中文"),
          "noms natifs des packs");

    QString contractPath = qEnvironmentVariable("RELAI_LANGUAGE_CONTRACT");
    if (contractPath.isEmpty())
        contractPath = QStringLiteral("docs/contracts/language-normalization.json");
    QFile contractFile(contractPath);
    const QJsonObject contractObj = contractFile.open(QIODevice::ReadOnly)
                                        ? QJsonDocument::fromJson(contractFile.readAll()).object()
                                        : QJsonObject();
    const QJsonArray normalizeCases = contractObj.value(QStringLiteral("normalize")).toArray();
    int contractFailures = 0;
    for (const QJsonValue& value : normalizeCases) {
        const QJsonObject entry = value.toObject();
        const QString input = entry.value(QStringLiteral("in")).toString();
        const QString want = entry.value(QStringLiteral("want")).toString();
        const QString got = i18n::normalizeCode(input);
        if (got != want) {
            std::printf("FAIL contrat langue: normalizeCode(\"%s\")=%s attendu %s\n", input.toUtf8().constData(),
                        got.toUtf8().constData(), want.toUtf8().constData());
            ++contractFailures;
        }
    }
    check(normalizeCases.size() >= 10, "contrat partage de normalisation de langue charge");
    check(contractFailures == 0, "normalisation de langue alignee sur Go (contrat partage)");

    check(i18n::resolveLanguage(QStringLiteral("auto"), QStringLiteral("fr")) == QStringLiteral("fr"),
          "auto + pack TeamSpeak fr -> fr");
    check(i18n::resolveLanguage(QStringLiteral("auto"), QStringLiteral("en")) == QStringLiteral("en"),
          "auto + pack TeamSpeak en -> en");
    check(i18n::resolveLanguage(QStringLiteral("auto"), QStringLiteral("de")) == QStringLiteral("en"),
          "auto + pack sans bundle -> EN");
    check(i18n::resolveLanguage(QStringLiteral("auto"), QString()) == QStringLiteral("en"), "auto sans pack -> EN");
    check(i18n::resolveLanguage(QStringLiteral("en"), QStringLiteral("fr")) == QStringLiteral("en"),
          "override en prioritaire sur pack fr");
    check(i18n::resolveLanguage(QStringLiteral("fr"), QStringLiteral("en")) == QStringLiteral("fr"),
          "override fr prioritaire sur pack en");
    check(i18n::resolveLanguage(QStringLiteral("de"), QStringLiteral("fr")) == QStringLiteral("en"),
          "override sans bundle -> EN");
    check(i18n::resolveLanguage(QStringLiteral("fr-FR"), QStringLiteral("en")) == QStringLiteral("fr"),
          "code regional normalise");
    check(i18n::resolveLanguage(QStringLiteral("auto"), QStringLiteral("es")) == QStringLiteral("es"),
          "auto + pack TeamSpeak es -> es");
    check(i18n::resolveLanguage(QStringLiteral("auto"), QStringLiteral("zh")) == QStringLiteral("zh"),
          "auto + pack TeamSpeak zh -> zh");
    check(i18n::resolveLanguage(QStringLiteral("auto"), QStringLiteral("ru")) == QStringLiteral("ru"),
          "auto + pack TeamSpeak ru -> ru");
    check(i18n::resolveLanguage(QStringLiteral("es"), QStringLiteral("fr")) == QStringLiteral("es"),
          "override es prioritaire sur pack fr");

    const QString settingsKey = QString::fromUtf8("Param\xC3\xA8"
                                                  "tres de mon stream");
    i18n::setPreference(QStringLiteral("fr"));
    check(i18n::preference() == QStringLiteral("fr") && i18n::activeLanguage() == QStringLiteral("fr"),
          "preference fr active");
    check(i18n::text(settingsKey) == settingsKey, "traduction FR");
    i18n::setPreference(QStringLiteral("en"));
    check(i18n::text(settingsKey) == QStringLiteral("My stream settings"), "traduction EN");
    check(i18n::text(QStringLiteral("Cle absente")) == QStringLiteral("Cle absente"), "cle absente -> source");
    check(i18n::statusText(QStringLiteral("En direct (avec son)")) == QStringLiteral("Live (with audio)"),
          "statut Go traduit en EN");
    check(i18n::statusText(QStringLiteral("Echec : boom")) == QStringLiteral("Failed: boom"),
          "prefixe Echec traduit en EN");
    check(i18n::requestLabel(QStringLiteral("Bob demande a voir")) == QStringLiteral("Bob requests to watch"),
          "demande de visionnage traduite en EN");
    check(i18n::requestLabel(QStringLiteral("Bob demande a voir : salut")) ==
              QStringLiteral("Bob requests to watch: salut"),
          "demande de visionnage avec motif traduite en EN");
    check(i18n::text(QStringLiteral("Vidéo")) == QStringLiteral("Video"), "cle Vidéo traduite en EN");
    i18n::setPreference(QStringLiteral("es"));
    check(i18n::activeLanguage() == QStringLiteral("es"), "preference es active");
    check(i18n::text(settingsKey) == QString::fromUtf8("Ajustes de mi stream"), "traduction ES");
    check(i18n::statusText(QStringLiteral("Echec : boom")) == QStringLiteral("Fallo: boom"),
          "prefixe Echec traduit en ES");
    check(i18n::requestLabel(QStringLiteral("Bob demande a voir : salut")) == QStringLiteral("Bob solicita ver: salut"),
          "demande de visionnage avec motif traduite en ES");
    i18n::setPreference(QStringLiteral("zh"));
    check(i18n::activeLanguage() == QStringLiteral("zh"), "preference zh active");
    check(i18n::text(settingsKey) == QString::fromUtf8("我的直播设置"), "traduction ZH");
    check(i18n::statusText(QStringLiteral("En direct (avec son)")) == QString::fromUtf8("直播中（带声音）"),
          "statut Go traduit en ZH");
    check(i18n::requestLabel(QStringLiteral("Bob demande a voir")) == QString::fromUtf8("Bob 请求观看"),
          "demande de visionnage traduite en ZH");
    i18n::setPreference(QStringLiteral("ru"));
    check(i18n::activeLanguage() == QStringLiteral("ru"), "preference ru active");
    check(i18n::text(settingsKey) == QString::fromUtf8("Настройки моего стрима"), "traduction RU");
    check(i18n::statusText(QStringLiteral("Erreur : boom")) == QString::fromUtf8("Ошибка: boom"),
          "prefixe Erreur traduit en RU");
    check(i18n::requestLabel(QStringLiteral("Bob demande a voir")) == QString::fromUtf8("Bob запрашивает просмотр"),
          "demande de visionnage traduite en RU");
    i18n::setPreference(QStringLiteral("auto"));

    QTemporaryDir dir;
    const QString dbPath = dir.path() + QStringLiteral("/settings.db");
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath).isEmpty(), "settings.db absent -> detection vide");
    createSettingsDb(dbPath, QString(), QString(), QString());
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath).isEmpty(), "Language NULL -> systeme (detection vide)");
    createSettingsDb(dbPath, QStringLiteral("French"), QString(), QString());
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath) == QStringLiteral("fr"), "Language French -> fr");
    createSettingsDb(dbPath, QStringLiteral("lagos_en.qm"), QString(), QString());
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath) == QStringLiteral("en"), "Language lagos_en.qm -> en");
    createSettingsDb(dbPath, QStringLiteral("System Default"), QString(), QString());
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath).isEmpty(), "Language System Default -> systeme");
    createSettingsDb(dbPath, QStringLiteral("addon-de"), QStringLiteral("addon-de"),
                     QStringLiteral("name=German\ntype=TRANSLATION\ninfo=lagos_de.qm"));
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath) == QStringLiteral("de"), "addon de traduction -> code pack");
    createSettingsDb(dbPath, QStringLiteral("Spanish"), QString(), QString());
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath) == QStringLiteral("es"), "Language Spanish -> es");
    createSettingsDb(dbPath, QStringLiteral("Mandarin"), QString(), QString());
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath) == QStringLiteral("zh"), "Language Mandarin -> zh");
    createSettingsDb(dbPath, QString::fromUtf8("Русский"), QString(), QString());
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath) == QStringLiteral("ru"), "Language Русский -> ru");
    createSettingsDb(dbPath, QStringLiteral("lagos_zh.qm"), QString(), QString());
    check(i18n::detectTeamSpeakLanguageFromDb(dbPath) == QStringLiteral("zh"), "Language lagos_zh.qm -> zh");
    createSettingsDb(dbPath, QStringLiteral("French"), QString(), QString());
    const QString detectedFromDb = i18n::detectTeamSpeakLanguageFromDb(dbPath);
    check(detectedFromDb == QStringLiteral("fr") &&
              i18n::resolveLanguage(QStringLiteral("auto"), detectedFromDb) == QStringLiteral("fr"),
          "pack TeamSpeak fr resolu vers bundle fr");

    std::printf("RESULT failures=%d\n", failures);
    return failures ? 1 : 0;
}
