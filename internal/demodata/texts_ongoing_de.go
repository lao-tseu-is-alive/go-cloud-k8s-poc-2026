package demodata

// ongoingDE is the German ongoing work (DEMO_SCRIPT §4.8 to §4.13).
var ongoingDE = ongoingText{
	Chalet: chaletText{
		CaseTitle:       "Chalet des Pins — Umbau und Dämmung",
		CaseDescription: "Umbau eines Chalets aus den 1950er-Jahren: Dämmung der Gebäudehülle, neues Dach und Solarpanels.",
		BuildingName:    "Chalet des Pins, chemin des Pins 9",
		RequestForm: docText{Title: "Baugesuch — Chalet des Pins", Lines: []string{
			"Gesuchstellerin: Frau Hélène Duc, chemin des Pins 9.",
			"Arbeiten: Aussendämmung, Dachsanierung, 24 m² Solarpanels.",
			"Beilagen: Pläne, Energienachweis.",
		}},
		Plan: docText{Title: "Pläne und Schnitte — Chalet des Pins", Lines: []string{
			"Nord- und Südfassade, Dachschnitt.",
			"Solarpanels in die Südseite des Dachs integriert, Firsthöhe unverändert.",
		}},
		Filed:              entryText{Title: "Gesuch eingereicht", Body: "Baugesuch am Schalter eingegangen, mit Plänen und Energienachweis."},
		CheckTask:          "Vollständigkeit des Dossiers prüfen",
		CheckNote:          "Dossier vollständig.",
		CirculationTitle:   "Stellungnahmen der Dienste — Chalet des Pins",
		CirculationMessage: "Bitte senden Sie uns Ihre Stellungnahme zum Umbau des Chalet des Pins.",
		RoadsAnswer:        "Positive Stellungnahme: Die Baustellenzufahrt über den chemin des Pins ist ausserhalb der Schulzeiten möglich.",
		DecisionTask:       "Entscheid vorbereiten, sobald die Stellungnahmen vorliegen",
	},
	Cedar: cedarText{
		CaseTitle:       "Fällung einer kranken Zeder, Parc de la Roseraie",
		CaseDescription: "Eine Anwohnerin meldet eine absterbende Zeder, deren Äste auf den Parkweg fallen.",
		TreeName:        "Zeder im Parc de la Roseraie",
		TreeDescription: "Tote Äste, kahle Krone, ein Ast auf den Weg gefallen.",
		PineName:        "Schwarzkiefer beim Spielplatz",
		PineDescription: "Schräger Stamm, Rinde am Fuss gerissen.",
		Letter: docText{Title: "E-Mail von Frau Isabelle Rey — Zeder im Parc de la Roseraie", Lines: []string{
			"Sehr geehrte Damen und Herren",
			"Die grosse Zeder beim Parkeingang verliert seit dem Herbst Äste.",
			"Gestern ist ein Ast neben dem Spielplatz auf den Weg gefallen. Könnten Sie sie kontrollieren lassen?",
			"Isabelle Rey",
		}},
		Received:     entryText{Title: "Meldung eingegangen", Body: "E-Mail von Frau Rey: Äste neben dem Spielplatz heruntergefallen."},
		VisitTask:    "Gesundheitszustand der Zeder vor Ort prüfen",
		CallbackTask: "Frau Rey zurückrufen und über das weitere Vorgehen informieren",
	},
	Letter: letterText{
		Name:        "Ankündigung einer Baumkontrolle",
		Description: "Antwortet der Person, die einen Baum gemeldet hat: die kontrollierten Bäume und das weitere Vorgehen.",
		Sender:      []string{"Gemeinde Goéland-sur-Lac", "{manager.name|Baumpflege}"},
		Recipient:   []string{"{requester.name|Camille Exemple}", "{requester.street|Rue des Exemples 1}", "{requester.locality|1000 Goéland-sur-Lac}"},
		Subject: []string{
			"Goéland-sur-Lac, {letter.date|15. März 2030}",
			"{case.title|Fällung einer Linde, place du Marché}",
			"Unsere Referenz: ABA {case.reference|2030-000001}",
		},
		Opening: []string{
			"Sehr geehrte Damen und Herren",
			"Wir danken Ihnen für Ihre Meldung. Unser Dienst kontrolliert den Zustand der folgenden Bäume vor Ort:",
		},
		Columns: []string{"Nr.", "Baum", "Beobachtungen"},
		Rows: [][]string{
			{"{trees[].number|1}", "{trees[].name|Linde der place du Marché}", "{trees[].description|Lichtes Laub}"},
			{"2", "Ahorn beim Brunnen", "Gespaltener Ast"},
		},
		Closing: []string{
			"Falls ein Baum gefällt werden muss, wird eine Bewilligung erteilt und ein neuer Baum gepflanzt. Wir informieren Sie über das Ergebnis der Kontrolle.",
			"Freundliche Grüsse",
		},
		Signature: []string{"{letter.author|Dominique Fictif}", "{manager.name|Baumpflege}"},
	},
	Terrace: terraceText{
		CaseTitle:       "Sommerterrasse des Café du Lac",
		CaseDescription: "Gesuch um Benützung des Trottoirs für eine Terrasse mit 12 Tischen, von Mai bis September.",
		TerraceName:     "Terrasse des Café du Lac, rue du Lac 3",
		Request: docText{Title: "Gesuch um Benützung des öffentlichen Grundes — Café du Lac", Lines: []string{
			"Gesuchsteller: Café du Lac Sàrl, rue du Lac 3.",
			"Fläche: 18 m² Trottoir, 12 Tische, von Mai bis September.",
			"Fussgängerdurchgang von 1,50 m bleibt frei.",
		}},
		Received:       entryText{Title: "Gesuch eingegangen", Body: "Terrassengesuch mit Flächenplan."},
		CheckTask:      "Flächenplan und Fussgängerdurchgang prüfen",
		LightingTask:   "Öffentliche Beleuchtung bei der Terrasse prüfen",
		ReassignReason: "Chloé abwesend: an die Einheit Öffentliche Beleuchtung übertragen",
	},
	Bench: benchText{
		CaseTitle:       "Anliegen — Sitzbank am square des Tilleuls",
		CaseDescription: "Herr Tutu wünscht eine Sitzbank am square des Tilleuls für die älteren Menschen des Quartiers.",
		Letter: docText{Title: "Brief von Herrn Jean Tutu — Sitzbank am square des Tilleuls", Lines: []string{
			"Sehr geehrte Damen und Herren",
			"Die älteren Menschen des Quartiers können sich am square des Tilleuls nirgends hinsetzen.",
			"Ich bitte Sie, dort eine Sitzbank im Schatten aufzustellen.",
			"Jean Tutu",
		}},
		Received:     entryText{Title: "Anliegen eingegangen", Body: "Brief von Herrn Tutu: Wunsch nach einer Sitzbank am square des Tilleuls."},
		CallbackTask: "Herrn Tutu zurückrufen",
		OrderTask:    "Sitzbank bestellen",
		CancelReason: "Doppelt: die Bestellung erfolgt durch die Parkanlagen",
		VisitTask:    "Standort der Sitzbank festlegen",
		VisitNote:    "Standort unter der grossen Linde festgelegt.",
		ReopenReason: "Die Linde wird zurückgeschnitten: der Standort ist zu überprüfen",
		InfoRequest:  entryText{Title: "Standort der Sitzbank", Body: "Die grosse Linde wird diesen Winter zurückgeschnitten. Möchten Sie die Sitzbank lieber beim Brunnen oder entlang des Wegs? Ein Foto des gewünschten Orts würde uns helfen."},
	},
	NewSubsidy: newSubsidyText{
		CaseTitle:       "Förderbeitrag — Wärmepumpe, rue du Midi 7",
		CaseDescription: "Fördergesuch für den Ersatz eines Ölkessels durch eine Wärmepumpe.",
		BuildingName:    "Haus, rue du Midi 7",
		Form: docText{Title: "Gesuchsformular Förderbeitrag — rue du Midi 7", Lines: []string{
			"Gesuchsteller: Herr Karim Haddad, rue du Midi 7.",
			"Arbeiten: Luft-Wasser-Wärmepumpe anstelle eines Ölkessels.",
			"Beilagen: Offerte, Einkommensbescheinigung.",
		}},
		Filed:       entryText{Title: "Gesuch eingereicht", Body: "Formular, Offerte und Einkommensbescheinigung eingegangen."},
		CheckTask:   "Unterlagen des Gesuchs prüfen",
		GrantReason: "Der Einbau braucht eine Bewilligung: die Bauverwaltung verfolgt das Dossier mit der Energie",
	},
	Online: onlineText{
		Types: map[string]label{
			caseCitizenReport: {"Ein Problem auf der Strasse melden", "Schlagloch, defekte Strassenlampe, kaputte Bank, Sprayereien... Geben Sie den Ort so genau wie möglich an (Strasse, Nummer, Anhaltspunkt) und fügen Sie wenn möglich ein Foto bei."},
			caseGeneric:       {"Anderes Anliegen", "Passt Ihr Anliegen zu keiner anderen Auswahl? Beschreiben Sie es: die Gemeindekanzlei leitet es an die zuständige Dienststelle weiter."},
		},
		Title: "Lockerer Schachtdeckel — chemin des Écoliers",
		Text:  "Guten Abend\nDer Schachtdeckel vor dem Schulhaus am chemin des Écoliers bewegt sich, wenn man darauf tritt, und steht einige Zentimeter vor. Jeden Morgen gehen dort Kinder vorbei.\nVielen Dank im Voraus\nJean Tutu",
	},
}

// groupsDE names the German demo security groups.
var groupsDE = groupsText{
	Salubrity:            label{"Kommission für Hygiene und Sauberkeit", "Strassen, Soziales und Parkanlagen, für wiederkehrende Beschwerden"},
	SalubrityGrantReason: "Wiederkehrende Beschwerde, von der Kommission für Hygiene und Sauberkeit verfolgt",
	EnergyPlanning:       label{"Arbeitsgruppe Energie und Bau", "Bauverwaltung und Energie, für Förderbeiträge mit Baubewilligung"},
}
