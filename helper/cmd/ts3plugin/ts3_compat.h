#pragma once

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#define RELAI_TS3_PATCH_MAX 32

// Contrat binaire TS3 interne (RVA, hooks, offsets d'objets) pour une version
// donnee du client. Toute valeur dependant du binaire ts3client vit ici ; le
// reste du code ne doit manipuler que le profil retourne par cette table.
typedef struct Ts3CompatHooks {
    uintptr_t recv_rva;
    size_t recv_patch_len;
    unsigned char recv_prologue[RELAI_TS3_PATCH_MAX];
    uintptr_t send_rva;
    size_t send_patch_len;
    unsigned char send_prologue[RELAI_TS3_PATCH_MAX];
} Ts3CompatHooks;

typedef struct Ts3CompatPacket {
    uintptr_t alloc_rva;
    uintptr_t ctor_rva;
    uintptr_t lock_rva;
    uintptr_t unlock_rva;
    size_t packet_size;
    uintptr_t self_mutex_offset;
    uintptr_t self_field_offset;
    uintptr_t self_handler_offset;
    uintptr_t handler_send_vtable_offset;
    uintptr_t packet_data_offset;
    uintptr_t packet_size_offset;
    size_t packet_prefix_len;
} Ts3CompatPacket;

typedef struct Ts3CompatToolbar {
    uintptr_t main_window_toolbar_offset;
    uintptr_t main_window_action_map_offset;
    uintptr_t rebuild_rva;
    size_t rebuild_prologue_len;
    unsigned char rebuild_prologue[RELAI_TS3_PATCH_MAX];
    int default_away_button_id;
    int default_speaker_button_id;
} Ts3CompatToolbar;

typedef struct Ts3CompatProfile {
    const char* version;
    const char* build;
    const char* stable_version;
    const char* lib_version;
    Ts3CompatHooks hooks;
    Ts3CompatPacket packet;
    Ts3CompatToolbar toolbar;
} Ts3CompatProfile;

const Ts3CompatProfile* ts3_compat_profiles(size_t* count);
size_t ts3_compat_count(void);
const Ts3CompatProfile* ts3_compat_find_version(const char* version);
int ts3_compat_supports(const char* version);
const char* ts3_compat_required_label(void);
const char* ts3_compat_required_version(void);

#ifdef __cplusplus
}
#endif
