package billing

import "fmt"

func Quota(tierCents int) (workspaces int, conversations int, err error) {
	switch tierCents {
	case 4900:
		return 1, 2000, nil
	case 12900:
		return 3, 10000, nil
	case 24900:
		return 8, 40000, nil
	case 34900:
		return 25, 100000, nil
	case 69900:
		return 80, 400000, nil
	default:
		return 0, 0, fmt.Errorf("unknown tier %d", tierCents)
	}
}
