#pragma once
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// Analyse pure des lignes de commande TS3/TS6 (aucun etat, aucune dependance
// Windows) : testee par ctests/test_ts3parse.c.

// Extrait la partie majeure de "virtualserver_version=" dans une ligne
// initserver. Retourne 1 et ecrit *major si la cle existe, 0 sinon.
int ts3_parse_server_major(const char* line, int* major);

// Extrait la valeur d'un champ cle=valeur TS3 (s'arrete sur espace/CR/LF),
// decode les sequences d'echappement \s \p \n \r \t et les echappements
// inconnus (\x -> x). Ecrit une chaine vide si absent ou trop petit.
void ts3_extract_escaped_field(const char* line, const char* key, char* out, int cap);

#ifdef __cplusplus
}
#endif
