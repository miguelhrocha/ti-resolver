package combat

type Technology struct {
	ID      string
	Name    string
	Color   string
	Summary string
}

var Technologies = map[string]Technology{
	"plasma-scoring": {
		ID: "plasma-scoring", Name: "Plasma Scoring", Color: "Red",
		Summary: "Adds 1 extra die to this side's Space Cannon and Bombardment rolls.",
	},
	"magen-defense-grid": {
		ID: "magen-defense-grid", Name: "Magen Defense Grid", Color: "Red",
		Summary: "Produces 1 hit at the start of ground combat while this side has a PDS on the planet.",
	},
	"duranium-armor": {
		ID: "duranium-armor", Name: "Duranium Armor", Color: "Red",
		Summary: "Repairs 1 damaged unit after each combat round that did not use Sustain Damage.",
	},
	"assault-cannon": {
		ID: "assault-cannon", Name: "Assault Cannon", Color: "Red",
		Summary: "Destroys 1 opposing non-fighter ship at the start of space combat while this side has 3 or more non-fighter ships.",
	},
	"antimass-deflectors": {
		ID: "antimass-deflectors", Name: "Antimass Deflectors", Color: "Blue",
		Summary: "Applies -1 to opposing Space Cannon rolls against this side.",
	},
	"graviton-laser-system": {
		ID: "graviton-laser-system", Name: "Graviton Laser System", Color: "Yellow",
		Summary: "Assigns this side's Space Cannon hits to non-fighter ships first.",
	},
	"x-89-bacterial-weapon": {
		ID: "x-89-bacterial-weapon", Name: "X-89 Bacterial Weapon", Color: "Green",
		Summary: "Destroys all ground forces on the planet when this side's Bombardment produces at least 1 hit.",
	},
}

var technologyOrder = []string{
	"antimass-deflectors",
	"assault-cannon",
	"duranium-armor",
	"graviton-laser-system",
	"magen-defense-grid",
	"plasma-scoring",
	"x-89-bacterial-weapon",
}

// SortedTechnologies lists every combat technology alphabetically.
func SortedTechnologies() []Technology {
	technologies := make([]Technology, 0, len(technologyOrder))
	for _, id := range technologyOrder {
		technologies = append(technologies, Technologies[id])
	}
	return technologies
}
