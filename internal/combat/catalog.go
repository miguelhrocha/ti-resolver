package combat

import "sort"

type ModifierCategory string

const (
	ActionCard ModifierCategory = "Action cards"
	Law        ModifierCategory = "Laws in play"
)

type Modifier struct {
	ID       string
	Name     string
	Summary  string
	Category ModifierCategory
}

var Modifiers = map[string]Modifier{
	"morale-boost": {
		ID: "morale-boost", Name: "Morale Boost", Category: ActionCard,
		Summary: "Applies +1 to this side's combat rolls during the first round of combat.",
	},
	"fighter-prototype": {
		ID: "fighter-prototype", Name: "Fighter Prototype", Category: ActionCard,
		Summary: "Applies +2 to this side's fighter combat rolls during the first round of combat.",
	},
	"shields-holding": {
		ID: "shields-holding", Name: "Shields Holding", Category: ActionCard,
		Summary: "Cancels up to 2 hits produced against this side once per battle.",
	},
	"prophecy-of-ixth": {
		ID: "prophecy-of-ixth", Name: "Prophecy of Ixth", Category: Law,
		Summary: "Applies +1 to this side's fighter combat rolls.",
	},
	"publicize-weapon-schematics": {
		ID: "publicize-weapon-schematics", Name: "Publicize Weapon Schematics", Category: Law,
		Summary: "War suns on this side lose Sustain Damage.",
	},
}

var modifierOrder = []string{
	"fighter-prototype",
	"morale-boost",
	"shields-holding",
	"prophecy-of-ixth",
	"publicize-weapon-schematics",
}

// ModifierCategories lists the categories in the order they are shown.
func ModifierCategories() []ModifierCategory {
	return []ModifierCategory{ActionCard, Law}
}

// ModifierGroups groups every modifier by category, alphabetically within each group.
func ModifierGroups() map[ModifierCategory][]Modifier {
	groups := map[ModifierCategory][]Modifier{}
	for _, id := range modifierOrder {
		modifier := Modifiers[id]
		groups[modifier.Category] = append(groups[modifier.Category], modifier)
	}
	for _, group := range groups {
		sort.Slice(group, func(i, j int) bool { return group[i].Name < group[j].Name })
	}
	return groups
}
