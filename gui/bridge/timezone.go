package main

import "time"

// setTimeZone makes the zone of the device the local one, which "date" and
// "ls -l" show. Go does not look for it on iOS and takes UTC. data is the
// zone in the format of tzfile(5), with the changes to and from summer time.
// Without it the zone stays at the offset from UTC, in seconds, under the
// name abbr.
func setTimeZone(data []byte, abbr string, offset int) {
	loc, err := time.LoadLocationFromTZData("Local", data)
	if err != nil {
		loc = time.FixedZone(abbr, offset)
	}
	time.Local = loc
}
