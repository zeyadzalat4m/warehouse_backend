package validator

func IsKnownPermission(permission string, known []string) bool {
	for _, value := range known {
		if value == permission {
			return true
		}
	}
	return false
}
