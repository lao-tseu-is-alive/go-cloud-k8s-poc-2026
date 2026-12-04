package demodata

// Invented names of the background (DEMO_SCRIPT §5): common first and last
// names of a Swiss language region combined at random, generic street names
// and company names built from them. They are not texts: the French and the
// English demos share the names of French-speaking Switzerland, the German
// demo (GLD-083) has those of German-speaking Switzerland; the heroes keep
// theirs in every language.

// backgroundNames are the name lists of one language region.
type backgroundNames struct {
	// FirstNames are first names of the persons, by salutation (true: Madame).
	FirstNames map[bool][]string
	// LastNames are last names of the persons and companies.
	LastNames []string
	// Trades are the kinds of companies.
	Trades []backgroundTrade
	// Streets are the streets of the addresses.
	Streets []string
}

// namesFor returns the name lists of the demo language lang.
func namesFor(lang string) *backgroundNames {
	if lang == "de" {
		return &namesAlemannic
	}
	return &namesRomand
}

// namesRomand are the names of French-speaking Switzerland.
var namesRomand = backgroundNames{
	FirstNames: romandFirstNames, LastNames: romandLastNames, Trades: romandTrades, Streets: romandStreets,
}

// romandFirstNames are first names of the background persons, by salutation.
var romandFirstNames = map[bool][]string{ // true: Madame
	true: {
		"Anne", "Camille", "Catherine", "Céline", "Chantal", "Christine", "Élodie", "Fanny",
		"Florence", "Isabelle", "Julie", "Laure", "Léa", "Manon", "Marie", "Mathilde",
		"Nathalie", "Nicole", "Sandrine", "Sophie", "Valérie", "Yvonne",
	},
	false: {
		"Alain", "André", "Bernard", "Cédric", "Christophe", "Daniel", "Didier", "Éric",
		"Fabien", "François", "Gilles", "Jacques", "Jean-Marc", "Julien", "Laurent", "Luc",
		"Marc", "Nicolas", "Olivier", "Patrick", "Pierre", "Yves",
	},
}

// romandLastNames are last names of the background persons and companies.
var romandLastNames = []string{
	"Aebischer", "Baud", "Berset", "Bovet", "Brélaz", "Buchs", "Burnand", "Chappuis",
	"Chevalley", "Cornaz", "Cuendet", "Curchod", "Décosterd", "Delacrétaz", "Desmeules", "Dubois",
	"Dufour", "Duperrex", "Estoppey", "Favez", "Forney", "Gavillet", "Genton", "Gilliéron",
	"Golay", "Gonin", "Grandjean", "Guignard", "Jaccard", "Jaunin", "Jordan", "Junod",
	"Lambelet", "Leuba", "Loup", "Magnin", "Marendaz", "Mermoud", "Meylan", "Monod",
	"Mottier", "Nicod", "Pasche", "Perrin", "Piguet", "Pittet", "Rapin", "Reymond",
	"Rochat", "Roulet", "Ruchet", "Savary", "Schmid", "Taillens", "Testuz", "Thévoz",
	"Vallotton", "Vuagniaux", "Vulliemin", "Zbinden",
}

// backgroundTrade is a kind of company: the words around its name and its
// organization category.
type backgroundTrade struct {
	prefix, suffix, category string
}

// romandTrades are the companies of the background.
var romandTrades = []backgroundTrade{
	{"Atelier", "Architectes SA", "BUREAU_ARCHITECTE"},
	{"Bureau", "Architecture Sàrl", "BUREAU_ARCHITECTE"},
	{"", "Ingénieurs Conseils SA", "BUREAU_INGENIEUR"},
	{"Menuiserie", "Sàrl", "METIER_BATIMENT"},
	{"", "Toitures Sàrl", "METIER_BATIMENT"},
	{"", "Chauffage Sanitaire SA", "METIER_BATIMENT"},
	{"", "Construction SA", "ENTREPRISE_TP"},
	{"Régie", "SA", "GERANCE_IMMOBILIERE"},
	{"Café", "", "CAFE_RESTO_HOTEL"},
	{"Boulangerie", "", "COMMERCE"},
	{"Garage", "SA", "COMMERCE"},
	{"Étude", "Avocats", "AVOCAT_JURISTE"},
	{"Fondation", "", "FONDATION"},
	{"PPE", "", "PPE"},
}

// romandStreets are the streets of the background addresses.
var romandStreets = []string{
	"avenue de la Gare", "avenue des Alpes", "avenue du Léman", "avenue de Rumine", "avenue de Morges",
	"avenue de Beaulieu", "avenue de Cour", "boulevard de Grancy", "chemin des Aubépines", "chemin des Cerisiers",
	"chemin du Couchant", "chemin des Écureuils", "chemin de la Forêt", "chemin des Glycines", "chemin du Levant",
	"chemin des Mésanges", "chemin du Muguet", "chemin des Roches", "place de la Riponne", "place du Marché",
	"route de Berne", "route du Signal", "rue Centrale", "rue de Bourg", "rue du Midi",
	"rue de la Paix", "rue du Petit-Chêne", "rue des Terreaux", "rue du Valentin", "rue de la Tour",
}

// namesAlemannic are the names of German-speaking Switzerland (GLD-083).
var namesAlemannic = backgroundNames{
	FirstNames: map[bool][]string{
		true: {
			"Andrea", "Barbara", "Brigitte", "Claudia", "Corinne", "Daniela", "Esther", "Franziska",
			"Gabriela", "Heidi", "Karin", "Katharina", "Lea", "Marianne", "Monika", "Nicole",
			"Regula", "Ruth", "Sandra", "Silvia", "Ursula", "Verena",
		},
		false: {
			"Adrian", "Andreas", "Beat", "Bruno", "Christian", "Daniel", "Hans", "Heinz",
			"Jürg", "Lukas", "Markus", "Martin", "Matthias", "Peter", "Reto", "Roland",
			"Simon", "Stefan", "Thomas", "Urs", "Walter", "Werner",
		},
	},
	LastNames: []string{
		"Ammann", "Bachmann", "Baumann", "Baumgartner", "Bieri", "Brunner", "Bühler", "Burri",
		"Egli", "Fischer", "Frei", "Frey", "Gerber", "Graf", "Gut", "Hofer",
		"Hofmann", "Huber", "Hug", "Imhof", "Kaufmann", "Keller", "Kälin", "Kunz",
		"Lehmann", "Lüthi", "Marti", "Meier", "Meyer", "Moser", "Müller", "Näf",
		"Roth", "Rüegg", "Schäfer", "Schmid", "Schneider", "Schwarz", "Sommer", "Stalder",
		"Steiner", "Stucki", "Studer", "Suter", "Tanner", "Vogel", "Vogt", "Wagner",
		"Weber", "Wenger", "Widmer", "Wirth", "Wyss", "Zaugg", "Zbinden", "Zehnder",
		"Zimmermann", "Zingg", "Zollinger", "Zürcher",
	},
	Trades: []backgroundTrade{
		{"", "Architekten AG", "BUREAU_ARCHITECTE"},
		{"Atelier", "Architektur GmbH", "BUREAU_ARCHITECTE"},
		{"", "Ingenieure AG", "BUREAU_INGENIEUR"},
		{"Schreinerei", "GmbH", "METIER_BATIMENT"},
		{"", "Bedachungen GmbH", "METIER_BATIMENT"},
		{"", "Heizung Sanitär AG", "METIER_BATIMENT"},
		{"", "Bau AG", "ENTREPRISE_TP"},
		{"Immobilien", "AG", "GERANCE_IMMOBILIERE"},
		{"Restaurant", "", "CAFE_RESTO_HOTEL"},
		{"Bäckerei", "", "COMMERCE"},
		{"Garage", "AG", "COMMERCE"},
		{"Advokatur", "", "AVOCAT_JURISTE"},
		{"Stiftung", "", "FONDATION"},
		{"STWEG", "", "PPE"},
	},
	Streets: []string{
		"Bahnhofstrasse", "Alpenstrasse", "Seestrasse", "Dorfstrasse", "Hauptstrasse",
		"Kirchgasse", "Schulstrasse", "Bergstrasse", "Lindenweg", "Kirschbaumweg",
		"Sonnenweg", "Eichhörnliweg", "Waldstrasse", "Glyzinienweg", "Rosenweg",
		"Meisenweg", "Maiglöckchenweg", "Felsenweg", "Marktplatz", "Rathausplatz",
		"Bernstrasse", "Höhenweg", "Mittelstrasse", "Obere Gasse", "Untere Gasse",
		"Friedensstrasse", "Gartenstrasse", "Turmstrasse", "Mühleweg", "Feldstrasse",
	},
}

// backgroundArea is the part of the map the background things lie in, in LV95
// metres (east min, north min, east max, north max): the town north of the
// lake shore, inside mapExtent.
var backgroundArea = [4]float64{2_536_500, 1_152_300, 2_540_500, 1_155_500}
