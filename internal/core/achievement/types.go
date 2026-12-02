/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package achievement hands the achievements to the accounts of the instance.
//
// The upstream backend keeps the achievements of an account in the profile of
// it, and it tells the account about every achievement it gets with a
// notification. The port does the same.
package achievement

// Types lists the names of the achievements an account may hold.
//
// The list is the one of the upstream backend, the list of the types of the
// achievements in the model of the profile of an account. The upstream backend
// checks the name of an achievement against it before the handler of the
// endpoint runs, so that a name that is not in it is refused with the invalid
// parameter error.
var Types = []string{
	"notes1",
	"notes10",
	"notes100",
	"notes500",
	"notes1000",
	"notes5000",
	"notes10000",
	"notes20000",
	"notes30000",
	"notes40000",
	"notes50000",
	"notes60000",
	"notes70000",
	"notes80000",
	"notes90000",
	"notes100000",
	"login3",
	"login7",
	"login15",
	"login30",
	"login60",
	"login100",
	"login200",
	"login300",
	"login400",
	"login500",
	"login600",
	"login700",
	"login800",
	"login900",
	"login1000",
	"passedSinceAccountCreated1",
	"passedSinceAccountCreated2",
	"passedSinceAccountCreated3",
	"loggedInOnBirthday",
	"loggedInOnNewYearsDay",
	"noteFavorited1",
	"myNoteFavorited1",
	"profileFilled",
	"markedAsCat",
	"following1",
	"following10",
	"following50",
	"following100",
	"following300",
	"followers1",
	"followers10",
	"followers50",
	"followers100",
	"followers300",
	"followers500",
	"followers1000",
	"collectAchievements30",
	"viewAchievements3min",
	"iLoveMisskey",
	"foundTreasure",
	"client30min",
	"client60min",
	"noteDeletedWithin1min",
	"postedAtLateNight",
	"postedAt0min0sec",
	"selfQuote",
	"htl20npm",
	"viewInstanceChart",
	"outputHelloWorldOnScratchpad",
	"open3windows",
	"driveFolderCircularReference",
	"reactWithoutRead",
	"clickedClickHere",
	"justPlainLucky",
	"setNameToSyuilo",
	"cookieClicked",
	"brainDiver",
	"smashTestNotificationButton",
	"tutorialCompleted",
	"bubbleGameExplodingHead",
	"bubbleGameDoubleExplodingHead",
}

// IsType reports whether the name names an achievement.
//
// The rules are the ones of the upstream AchievementService: an achievement
// that is not in the list of the types is not an achievement at all.
func IsType(name string) bool {
	for _, t := range Types {
		if t == name {
			return true
		}
	}
	return false
}
