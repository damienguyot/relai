#include "ts3_compat.h"

#include <stdio.h>
#include <string.h>

static int failures = 0;

#define CHECK(cond)                                                                                                    \
    do {                                                                                                               \
        if (!(cond)) {                                                                                                 \
            printf("FAIL %s:%d: %s\n", __FILE__, __LINE__, #cond);                                                     \
            failures++;                                                                                                \
        }                                                                                                              \
    } while (0)

static int bytes_equal(const unsigned char* got, const unsigned char* want, size_t len) {
    return memcmp(got, want, len) == 0;
}

int main(void) {
    size_t count = 0;
    const Ts3CompatProfile* profiles = ts3_compat_profiles(&count);
    CHECK(profiles != NULL);
    CHECK(count == 1);
    CHECK(ts3_compat_count() == 1);
    CHECK(ts3_compat_profiles(NULL) == profiles);

    const Ts3CompatProfile* profile = ts3_compat_find_version("3.6.2 [Build: 1695203293]");
    CHECK(profile == &profiles[0]);
    if (!profile)
        return 1;

    CHECK(strcmp(profile->version, "3.6.2") == 0);
    CHECK(strcmp(profile->build, "1695203293") == 0);
    CHECK(strcmp(profile->stable_version, "3.6.2 [Stable]") == 0);
    CHECK(strcmp(profile->lib_version, "3.6.2 [Build: 1695203293]") == 0);
    CHECK(strcmp(ts3_compat_required_version(), "3.6.2") == 0);
    CHECK(strcmp(ts3_compat_required_label(), "3.6.2 [Stable]") == 0);

    CHECK(ts3_compat_find_version("3.6.2 [Stable]") == profile);
    CHECK(ts3_compat_find_version("  \t3.6.2 [Stable]\r\n") == profile);
    CHECK(ts3_compat_find_version(" 3.6.2 [Build: 1695203293] ") == profile);
    CHECK(ts3_compat_find_version(NULL) == NULL);
    CHECK(!ts3_compat_supports(NULL));
    CHECK(ts3_compat_supports("3.6.2 [Stable]"));
    static const char* rejected[] = {
        "",
        "3.6.2",
        "3.6.1 [Stable]",
        "3.6.2 [Beta]",
        "3.6.2 [Build: 1695203292]",
        "3.6.3 [Build: 1695203293]",
        "3.6.2 [Build: 1695203293] extra",
    };
    for (size_t i = 0; i < sizeof(rejected) / sizeof(rejected[0]); i++)
        CHECK(ts3_compat_find_version(rejected[i]) == NULL);

    CHECK(profile->hooks.recv_rva == 0x614080);
    CHECK(profile->hooks.recv_patch_len == 16);
    static const unsigned char recv_prologue[16] = {
        0x48, 0x89, 0x5c, 0x24, 0x18, 0x55, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57,
    };
    CHECK(bytes_equal(profile->hooks.recv_prologue, recv_prologue, sizeof(recv_prologue)));
    CHECK(profile->hooks.send_rva == 0x63d2c0);
    CHECK(profile->hooks.send_patch_len == 15);
    static const unsigned char send_prologue[15] = {
        0x48, 0x8b, 0xc4, 0x55, 0x53, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57,
    };
    CHECK(bytes_equal(profile->hooks.send_prologue, send_prologue, sizeof(send_prologue)));

    CHECK(profile->packet.alloc_rva == 0xd6f73c);
    CHECK(profile->packet.ctor_rva == 0xd9d480);
    CHECK(profile->packet.lock_rva == 0xd7073a);
    CHECK(profile->packet.unlock_rva == 0xd70740);
    CHECK(profile->packet.packet_size == 0xb0);
    CHECK(profile->packet.self_mutex_offset == 0x338);
    CHECK(profile->packet.self_field_offset == 0x138);
    CHECK(profile->packet.self_handler_offset == 0x118);
    CHECK(profile->packet.handler_send_vtable_offset == 0x40);
    CHECK(profile->packet.packet_data_offset == 8);
    CHECK(profile->packet.packet_size_offset == 0x10);
    CHECK(profile->packet.packet_prefix_len == 11);

    CHECK(profile->toolbar.main_window_toolbar_offset == 0x38);
    CHECK(profile->toolbar.main_window_action_map_offset == 0x3a0);
    CHECK(profile->toolbar.rebuild_rva == 0x2335f0);
    CHECK(profile->toolbar.rebuild_prologue_len == 21);
    static const unsigned char rebuild_prologue[21] = {
        0x40, 0x55, 0x53, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56,
        0x48, 0x8b, 0xec, 0x48, 0x83, 0xec, 0x40, 0x48, 0x8b, 0xd9,
    };
    CHECK(bytes_equal(profile->toolbar.rebuild_prologue, rebuild_prologue, sizeof(rebuild_prologue)));
    CHECK(profile->toolbar.default_away_button_id == 0x01050006);
    CHECK(profile->toolbar.default_speaker_button_id == 0x0105000a);

    if (failures)
        printf("RESULT failures=%d\n", failures);
    return failures ? 1 : 0;
}
