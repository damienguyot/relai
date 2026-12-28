#include "ts3_compat.h"

#include <string.h>

// Source unique des constantes liees au binaire TeamSpeak 3. Ajouter une
// version = ajouter une entree complete ici, puis etendre les tests.
static const Ts3CompatProfile kTs3CompatProfiles[] = {
    {
        "3.6.2",
        "1695203293",
        "3.6.2 [Stable]",
        "3.6.2 [Build: 1695203293]",
        {
            0x614080,
            16,
            {0x48, 0x89, 0x5c, 0x24, 0x18, 0x55, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57},
            0x63d2c0,
            15,
            {0x48, 0x8b, 0xc4, 0x55, 0x53, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57},
        },
        {
            0xd6f73c,
            0xd9d480,
            0xd7073a,
            0xd70740,
            0xb0,
            0x338,
            0x138,
            0x118,
            0x40,
            8,
            0x10,
            11,
        },
        {
            0x38,
            0x3a0,
            0x2335f0,
            21,
            {0x40, 0x55, 0x53, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56,
             0x48, 0x8b, 0xec, 0x48, 0x83, 0xec, 0x40, 0x48, 0x8b, 0xd9},
            0x01050006,
            0x0105000a,
        },
    },
};

const Ts3CompatProfile* ts3_compat_profiles(size_t* count) {
    if (count)
        *count = sizeof(kTs3CompatProfiles) / sizeof(kTs3CompatProfiles[0]);
    return kTs3CompatProfiles;
}

size_t ts3_compat_count(void) {
    return sizeof(kTs3CompatProfiles) / sizeof(kTs3CompatProfiles[0]);
}

static int ts3_compat_is_space(char c) {
    return c == ' ' || c == '\t' || c == '\r' || c == '\n';
}

const Ts3CompatProfile* ts3_compat_find_version(const char* version) {
    if (!version)
        return NULL;
    const char* begin = version;
    while (*begin && ts3_compat_is_space(*begin))
        begin++;
    const char* end = begin + strlen(begin);
    while (end > begin && ts3_compat_is_space(end[-1]))
        end--;
    const size_t len = (size_t)(end - begin);
    const size_t count = ts3_compat_count();
    for (size_t i = 0; i < count; i++) {
        const Ts3CompatProfile* profile = &kTs3CompatProfiles[i];
        if ((strlen(profile->stable_version) == len && strncmp(begin, profile->stable_version, len) == 0) ||
            (strlen(profile->lib_version) == len && strncmp(begin, profile->lib_version, len) == 0)) {
            return profile;
        }
    }
    return NULL;
}

int ts3_compat_supports(const char* version) {
    return ts3_compat_find_version(version) != NULL;
}

const char* ts3_compat_required_label(void) {
    const size_t count = ts3_compat_count();
    return count ? kTs3CompatProfiles[0].stable_version : "";
}

const char* ts3_compat_required_version(void) {
    const size_t count = ts3_compat_count();
    return count ? kTs3CompatProfiles[0].version : "";
}
