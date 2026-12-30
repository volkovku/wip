package main

// SHA-256 of the fixture's reader file after Draft, each of five pages,
// the index, the corrected title, and the temporary unfinished edit.
var readerDigests = [...]string{
	"2cbfaf4c20c7513d1df2526f07cd40d1a473289ed319b7b9eec5074a7f01b60c",
	"9a4c71b864136eac7e9b6e505c3b82705f63b1b7701df854d1955ac9a01b848f",
	"fb8e2f0e68dbd1dfedf61dcd5bef229d00cea2ee25ef3945419546b97d2bfbd1",
	"1ca7c8feddabfdbb14f195f5bb81340c363ded5bf05f7808b52380431cab110e",
	"323ad102e9529e31ae48dae2ca72b19c67cdacb7309cf89258874f440f9de162",
	"1178c0998a5cf3cf61f9fdf3b6a37c80b7d67832f735c68ab7299e65272c91fd",
	"249c5b6c9f81ac825a0de87c875805c251adc2b72345007aed2f56f6abb4c03b",
	"655d5b1df9fe2ce7a10b362650a4a4b0ae743cbdd42f8ccad288c14312fa4f0e",
	"ff136baee5da8d41b07606062a0853b3289c37ce0e083f4b8e8067275b5f2ced",
}

func checkpointDigest(id int64) string {
	switch id {
	case 4:
		return readerDigests[0]
	case 8:
		return readerDigests[1]
	case 14:
		return readerDigests[2]
	case 20:
		return readerDigests[3]
	case 26:
		return readerDigests[4]
	case 32, 35, 41, 49:
		return readerDigests[5]
	case 63:
		return readerDigests[6]
	case 67:
		return readerDigests[7]
	}
	return ""
}

func liveDigest(p position) string {
	if p.phase == "A" {
		switch p.row {
		case 3, 4:
			return readerDigests[1]
		case 8, 9:
			return readerDigests[2]
		case 14, 15:
			return readerDigests[3]
		case 19, 20:
			return readerDigests[4]
		case 24, 25:
			return readerDigests[5]
		}
	}
	if p.phase == "B" {
		switch p.row {
		case 3:
			return readerDigests[8]
		case 25:
			return readerDigests[6]
		case 29:
			return readerDigests[7]
		}
	}
	return checkpointDigest(checkpointID(p))
}
