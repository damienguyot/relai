#pragma once

#include <QString>
#include <QStringList>

// Systeme de traduction du module Qt : bundles FR/EN/ES/ZH/RU embarques en
// ressources Qt (:/i18n/<code>.json). Les cles des bundles sont les textes
// sources francais (msgid) ; un texte absent du bundle actif retombe sur sa
// source.
namespace i18n {

// Traduit un texte source francais avec le bundle actif.
QString text(const char* source);
QString text(const QString& source);

// Traduit les libelles d'etat produits par Go et les libelles de demande de
// visionnage ("<pseudo> demande a voir[ : motif]").
QString statusText(const QString& status);
QString requestLabel(const QString& label);

// Preference : "auto" (suit le pack de langue TeamSpeak) ou code de bundle
// ("fr", "en", "es", "zh", "ru"). Resout vers le bundle existant, sinon "en".
void setPreference(const QString& preference);
QString preference();
QString activeLanguage();
QString teamSpeakLanguage();

// Fonctions de resolution/detection exposees pour les tests.
QString normalizeCode(const QString& raw);
QString detectTeamSpeakLanguage();
QString detectTeamSpeakLanguageFromDb(const QString& dbPath);
QString detectSystemLanguage();
QString resolveLanguage(const QString& preference, const QString& ts3Code);
bool hasBundle(const QString& code);
QStringList availablePacks();
QString packDisplayName(const QString& code);

} // namespace i18n

inline QString trText(const char* source) {
    return i18n::text(source);
}

inline QString trText(const QString& source) {
    return i18n::text(source);
}
