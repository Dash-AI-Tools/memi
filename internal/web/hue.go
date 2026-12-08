package web

// The web UI colours tiles and type chips with five fixed hues, each with a
// meaning: lime for money, orange for debts, blue for time, lavender for
// notes and memory, pink for Memi itself (and goals).

// typeHue returns the hue class for an entry type key. Built-in types map by
// meaning; custom types get no hue (a neutral chip), because a hue would
// claim a meaning the type may not have.
func typeHue(key string) string {
	switch key {
	case "expense":
		return "lime"
	case "debt":
		return "orange"
	case "event", "reminder", "task":
		return "blue"
	case "goal":
		return "pink"
	case "note":
		return "lavender"
	}
	return ""
}

// viewHue returns the hue a dashboard view takes from its type filter: the
// shared hue when every filtered type has the same one, otherwise none.
func viewHue(types []string) string {
	hue := ""
	for i, t := range types {
		h := typeHue(t)
		if i == 0 {
			hue = h
		} else if h != hue {
			return ""
		}
	}
	return hue
}

// viewExample is a sentence to tell an agent so an empty view gets its first
// entry, chosen by the view's first type filter.
func viewExample(types []string) string {
	key := ""
	if len(types) > 0 {
		key = types[0]
	}
	switch key {
	case "expense":
		return "I spent 45,000 on groceries today."
	case "debt":
		return "Luis owes me 20,000 for lunch."
	case "event":
		return "Dinner at my parents' on Sunday at 7."
	case "reminder", "task":
		return "Remind me to renew the car insurance on the 20th."
	case "goal":
		return "Our goal is to save 2,000,000 for the trip by June."
	case "note":
		return "Remember that the plumber's number is on the fridge."
	}
	return "Remember that we're out of coffee."
}
