package network

// Names is the station list: the code printed on a ticket and the name on the
// platform sign.
var Names = map[string]string{
	"WGT": "Westgate",
	"KLN": "Kiln Street",
	"FOU": "Foundry",
	"CEN": "Central",
	"ARC": "Arcade",
	"BEL": "Bell Yard",
	"EMB": "Embankment",
	"OAK": "Oakfield",
	"NPK": "North Park",
	"MUS": "Museum",
	"QUY": "Quay",
	"SFD": "Southfield",
	"TAN": "Tannery",
	"LKS": "Lakeside",
	"HGT": "Hillgate",
	"BRW": "Brewery",
	"DKY": "Dockyard",
	"WHF": "Wharf",
	"SLT": "Saltings",
	"PIE": "Pier Head",
	"FER": "Ferry Road",
	"MRS": "Marsh Halt",
	"APT": "Airport",
}

// OperatorNames is what each operator code stands for.
var OperatorNames = map[string]string{
	"MTC": "Meridian Transit Company",
	"NRL": "Northrail",
	"HSL": "Harbour and Southern Lines",
	"APX": "Airport Express Concession",
}

// City builds the network this service is set up for: four operators, five
// lines and six interchanges.
func City() *Network {
	built, err := New(
		Line{
			Code: "L1", Name: "Line 1", Operator: "MTC",
			Stations: []string{"WGT", "KLN", "FOU", "CEN", "ARC", "BEL", "EMB", "OAK"},
			Metres:   []int{1800, 1500, 2100, 1400, 1600, 2300, 2600},
		},
		Line{
			Code: "L2", Name: "Line 2", Operator: "MTC",
			Stations: []string{"NPK", "MUS", "CEN", "QUY", "SFD", "TAN", "LKS"},
			Metres:   []int{2000, 1700, 1300, 1900, 2200, 3100},
		},
		Line{
			Code: "L3", Name: "Line 3", Operator: "NRL",
			Stations: []string{"OAK", "HGT", "NPK", "BRW", "ARC", "DKY"},
			Metres:   []int{2400, 2900, 1800, 2000, 2500},
		},
		Line{
			Code: "L4", Name: "Line 4", Operator: "HSL",
			Stations: []string{"QUY", "WHF", "DKY", "SLT", "PIE", "FER"},
			Metres:   []int{1600, 2100, 3400, 2800, 3600},
		},
		Line{
			Code: "AX", Name: "Airport Express", Operator: "APX",
			Stations: []string{"CEN", "MRS", "APT"},
			Metres:   []int{12000, 8500},
		},
	)
	if err != nil {
		panic("the city network does not build: " + err.Error())
	}
	return built
}
