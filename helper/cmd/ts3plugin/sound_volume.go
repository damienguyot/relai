package main

/*
#cgo CFLAGS: -I${SRCDIR} -I${SRCDIR}/../../../refs/ts3client-pluginsdk/include
#include "plugin.h"
*/
import "C"

import (
	"fmt"
	"math"
)

// Le SDK TeamSpeak expose "volume_factor_wave" (Volume du pack de sons) en
// decibels via getPlaybackConfigValueAsFloat, alors que MCI attend un volume
// lineaire 0..1000.
const mciVolumeMax = 1000

var readStreamSoundVolumeDb = ts3WaveVolumeDb

func ts3WaveVolumeDb() (float64, bool) {
	var db C.float
	if C.relai_playback_wave_volume_db(&db) == 0 {
		return 0, false
	}
	return float64(db), true
}

func mciVolumeFromDb(db float64) int {
	if math.IsNaN(db) || db <= -100 {
		return 0
	}
	if math.IsInf(db, 1) {
		return mciVolumeMax
	}
	gain := math.Pow(10, db/20)
	if math.IsInf(gain, 1) {
		return mciVolumeMax
	}
	volume := int(math.Round(gain * mciVolumeMax))
	if volume < 0 {
		return 0
	}
	if volume > mciVolumeMax {
		return mciVolumeMax
	}
	return volume
}

func streamSoundVolumeCommand(alias string, volume int) string {
	if volume < 0 {
		volume = 0
	} else if volume > mciVolumeMax {
		volume = mciVolumeMax
	}
	return fmt.Sprintf("setaudio %s volume to %d", alias, volume)
}
