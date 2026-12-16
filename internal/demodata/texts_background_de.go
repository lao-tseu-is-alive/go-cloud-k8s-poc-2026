package demodata

// backgroundDE is the German background of profile demo (DEMO_SCRIPT §5).
var backgroundDE = backgroundText{
	Subjects: map[string][]string{
		caseBuildingPermit: {
			"Umbau eines Einfamilienhauses, %s", "Erweiterung eines Mehrfamilienhauses, %s", "Bau einer Garage, %s",
			"Montage von Solarpanels, %s", "Anbau eines Wintergartens, %s", "Abbruch eines Nebengebäudes, %s",
			"Aufstockung eines Mehrfamilienhauses, %s", "Dachausbau, %s",
		},
		caseOpposition: {
			"Einsprache gegen das Projekt, %s", "Einsprache von Nachbarn, %s", "Einsprache gegen die Aufstockung, %s",
		},
		caseTreeFelling: {
			"Fällung eines Baums, %s", "Fällung eines kranken Ahorns, %s", "Fällung einer Linde, %s",
			"Fällung und Ersatzpflanzung, %s",
		},
		caseAdvertising: {
			"Leuchtreklame, %s", "Plakatwand, %s", "Geschäftsschild, %s", "Markise mit Werbung, %s",
		},
		casePublicDomain: {
			"Terrasse auf dem Trottoir, %s", "Bauschuttmulde, %s", "Gerüst auf öffentlichem Grund, %s",
			"Marktstand, %s", "Umzug, reservierte Parkplätze, %s",
		},
		caseCitizenReport: {
			"Schlagloch, %s", "Defekte Strassenlampe, %s", "Illegale Abfallentsorgung, %s", "Beschädigte Sitzbank, %s",
			"Graffiti, %s", "Verstopfter Schacht, %s",
		},
		caseComplaint: {
			"Lärmbelästigung, %s", "Beschwerde wegen Gerüchen, %s", "Störendes Parkieren, %s", "Sauberkeit, %s",
			"Beschwerde wegen Rauch, %s",
		},
		caseEnergySubsidy: {
			"Förderbeitrag — Wärmepumpe, %s", "Förderbeitrag — Solarpanels, %s",
			"Förderbeitrag — Dachdämmung, %s", "Förderbeitrag — Fensterersatz, %s",
		},
		caseGeneric: {
			"Auskunftsgesuch, %s", "Gesuch um Wohnsitzbestätigung, %s", "Terminanfrage, %s",
		},
	},
	Description: "Dossier eröffnet auf Gesuch von %s.",
	Things: map[string]string{
		"BUILDING":      "Gebäude, %s",
		"PARCEL":        "Parzelle, %s",
		"TREE":          "Baum, %s",
		"STREET":        "Abschnitt, %s",
		"ADVERTISEMENT": "Reklame, %s",
	},
	Lines: documentLines{
		Case:      "Geschäft: %s",
		Reference: "Geschäftsnummer: %s",
		Party:     "Gesuchsteller/in: %s",
		Date:      "Datum: %s",
	},
	Bodies: map[string]string{
		docForm:           "Formular ausgefüllt und unterzeichnet, Beilagen geprüft.",
		docIncomingLetter: "Post am Schalter eingegangen und erfasst.",
		docPlan:           "Situationsplan und Schnitte, Massstab 1:100.",
		docSupporting:     "Mit dem Gesuch eingereichter Beleg.",
		docServiceOpinion: "Stellungnahme des Dienstes: positiv, mit den üblichen Auflagen.",
		docOpposition:     "Die Unterzeichnenden erheben Einsprache gegen das Projekt und verlangen, angehört zu werden.",
		docReport:         "Feststellung vor Ort.",
		docDecision:       "Der Gemeinderat hat über das Gesuch entschieden.",
		docOutgoingLetter: "Wir informieren Sie über die Erledigung Ihres Gesuchs.",
	},
	Received:      entryText{Title: "Gesuch eingegangen", Body: "Gesuch und Beilagen erfasst."},
	Decided:       entryText{Title: "Antwort versandt", Body: "Entscheid dem Gesuchsteller eröffnet."},
	ClosingReason: "Dossier erledigt",
}
