package notification

// texts are the words of a notification mail in one language.
type texts struct {
	// greeting starts the mail, followed by the person's name.
	greeting string
	// subjects are the subject line per category, before the case label.
	subjects map[Category]string
	// sentences say what happened, per category.
	sentences map[Category]string
	// caseLabel introduces the case's reference and title, punctuation included.
	caseLabel string
	// linkLabel introduces the link in the plain text, punctuation included.
	linkLabel string
	// open is the text of the HTML link.
	open string
	// footer explains the mail and where to stop it.
	footer string
	// digestSubject is the subject of a digest of several events (%d: their number).
	digestSubject string
	// digestIntro opens a digest.
	digestIntro string
	// digestMore counts the events a digest leaves out (%d).
	digestMore string
	// manage is the text of the link to the subscriptions page.
	manage string
	// events name the audit events a digest lists.
	events map[string]string
	// otherEvent names an event events does not.
	otherEvent string
}

// eventLabel names an audit event in a digest.
func (t texts) eventLabel(eventType string) string {
	if label, ok := t.events[eventType]; ok {
		return label
	}
	return t.otherEvent
}

// DefaultLang is the language of the mails when none is configured.
const DefaultLang = "fr"

// languages are the mail texts per language (GOELAND_NOTIFY_LANG).
var languages = map[string]texts{
	"fr": {
		greeting: "Bonjour",
		subjects: map[Category]string{
			CategoryTaskMine:      "Une tâche vous a été confiée",
			CategoryTaskUnit:      "Une tâche a été confiée à votre unité",
			CategoryCitizenAnswer: "Le requérant a répondu",
			CategoryShare:         "Un nouvel élément vous a été partagé",
			CategoryFiled:         "Votre demande a été enregistrée",
		},
		sentences: map[Category]string{
			CategoryTaskMine:      "Une tâche vous a été confiée dans l'affaire ci-dessous.",
			CategoryTaskUnit:      "Une tâche a été confiée à votre unité dans l'affaire ci-dessous ; elle attend d'être répartie.",
			CategoryCitizenAnswer: "Le requérant a répondu dans l'affaire ci-dessous.",
			CategoryShare:         "Un nouvel élément de votre demande vous a été partagé.",
			CategoryFiled:         "Votre demande a bien été enregistrée ; vous pouvez en suivre l'avancement en ligne.",
		},
		caseLabel:     "Affaire :",
		linkLabel:     "Lien :",
		open:          "Ouvrir dans Goéland",
		footer:        "Ce message est envoyé automatiquement par Goéland ; n'y répondez pas. Vous pouvez choisir les avis que vous recevez par courriel dans vos préférences.",
		digestSubject: "Goéland : %d nouveautés dans les affaires que vous suivez",
		digestIntro:   "Voici les nouveautés dans les affaires que vous suivez :",
		digestMore:    "… et %d autres, à voir dans Goéland.",
		manage:        "Gérer mes abonnements :",
		events: map[string]string{
			"TIMELINE_ENTRY_ADDED":     "Nouvelle entrée de suivi",
			"TIMELINE_ENTRY_VALIDATED": "Entrée de suivi validée",
			"RELATIONSHIP_LINKED":      "Document ajouté",
			"CASE_STATUS_CHANGED":      "Statut de l'affaire modifié",
			"CASE_CREATED":             "Nouvelle affaire ouverte",
			"TASK_CREATED":             "Tâche créée",
			"TASK_COMPLETED":           "Tâche terminée",
			"CIRCULATION_RESPONDED":    "Réponse à une circulation",
		},
		otherEvent: "Nouveauté",
	},
	"de": {
		greeting: "Guten Tag",
		subjects: map[Category]string{
			CategoryTaskMine:      "Ihnen wurde eine Aufgabe zugewiesen",
			CategoryTaskUnit:      "Ihrer Einheit wurde eine Aufgabe zugewiesen",
			CategoryCitizenAnswer: "Die gesuchstellende Person hat geantwortet",
			CategoryShare:         "Ein neues Element wurde mit Ihnen geteilt",
			CategoryFiled:         "Ihr Gesuch wurde erfasst",
		},
		sentences: map[Category]string{
			CategoryTaskMine:      "Ihnen wurde im unten genannten Geschäft eine Aufgabe zugewiesen.",
			CategoryTaskUnit:      "Ihrer Einheit wurde im unten genannten Geschäft eine Aufgabe zugewiesen; sie wartet auf ihre Verteilung.",
			CategoryCitizenAnswer: "Die gesuchstellende Person hat im unten genannten Geschäft geantwortet.",
			CategoryShare:         "Ein neues Element Ihres Gesuchs wurde mit Ihnen geteilt.",
			CategoryFiled:         "Ihr Gesuch wurde erfasst; Sie können seinen Stand online verfolgen.",
		},
		caseLabel:     "Geschäft:",
		linkLabel:     "Link:",
		open:          "In Goéland öffnen",
		footer:        "Diese Nachricht wird von Goéland automatisch versandt; bitte antworten Sie nicht darauf. In Ihren Einstellungen wählen Sie, welche Hinweise Sie per E-Mail erhalten.",
		digestSubject: "Goéland: %d Neuigkeiten in den Geschäften, denen Sie folgen",
		digestIntro:   "Das ist neu in den Geschäften, denen Sie folgen:",
		digestMore:    "… und %d weitere, in Goéland zu sehen.",
		manage:        "Meine Abonnemente verwalten:",
		events: map[string]string{
			"TIMELINE_ENTRY_ADDED":     "Neuer Verlaufseintrag",
			"TIMELINE_ENTRY_VALIDATED": "Verlaufseintrag validiert",
			"RELATIONSHIP_LINKED":      "Dokument hinzugefügt",
			"CASE_STATUS_CHANGED":      "Status des Geschäfts geändert",
			"CASE_CREATED":             "Neues Geschäft eröffnet",
			"TASK_CREATED":             "Aufgabe erstellt",
			"TASK_COMPLETED":           "Aufgabe erledigt",
			"CIRCULATION_RESPONDED":    "Antwort auf eine Zirkulation",
		},
		otherEvent: "Neuigkeit",
	},
	"en": {
		greeting: "Hello",
		subjects: map[Category]string{
			CategoryTaskMine:      "A task was assigned to you",
			CategoryTaskUnit:      "A task was assigned to your unit",
			CategoryCitizenAnswer: "The requester answered",
			CategoryShare:         "A new item was shared with you",
			CategoryFiled:         "Your request was registered",
		},
		sentences: map[Category]string{
			CategoryTaskMine:      "A task was assigned to you in the case below.",
			CategoryTaskUnit:      "A task was assigned to your unit in the case below; it waits to be dispatched.",
			CategoryCitizenAnswer: "The requester answered in the case below.",
			CategoryShare:         "A new item of your request was shared with you.",
			CategoryFiled:         "Your request was registered; you can follow it online.",
		},
		caseLabel:     "Case:",
		linkLabel:     "Link:",
		open:          "Open in Goéland",
		footer:        "This message is sent automatically by Goéland; do not reply to it. You choose which notices you receive by e-mail in your preferences.",
		digestSubject: "Goéland: %d updates in the cases you follow",
		digestIntro:   "Here is what is new in the cases you follow:",
		digestMore:    "… and %d more, to see in Goéland.",
		manage:        "Manage my subscriptions:",
		events: map[string]string{
			"TIMELINE_ENTRY_ADDED":     "New timeline entry",
			"TIMELINE_ENTRY_VALIDATED": "Timeline entry validated",
			"RELATIONSHIP_LINKED":      "Document added",
			"CASE_STATUS_CHANGED":      "Case status changed",
			"CASE_CREATED":             "New case opened",
			"TASK_CREATED":             "Task created",
			"TASK_COMPLETED":           "Task completed",
			"CIRCULATION_RESPONDED":    "Circulation answer",
		},
		otherEvent: "Update",
	},
}

// Languages lists the supported mail languages.
func Languages() []string { return []string{"fr", "de", "en"} }

// textsFor returns the texts of a language, French when it is unknown.
func textsFor(lang string) texts {
	if t, ok := languages[lang]; ok {
		return t
	}
	return languages[DefaultLang]
}
