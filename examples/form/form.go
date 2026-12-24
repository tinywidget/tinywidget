// Package form is a page with text fields, to try the keyboard.
package form

import (
	"strconv"
	"unicode/utf8"

	tw "github.com/tinywidget/tinywidget"
)

// New builds the app's screen.
func New() tw.Widget {
	name, email := &tw.TextEditingController{}, &tw.TextEditingController{}
	password, note := &tw.TextEditingController{}, &tw.TextEditingController{}
	problem, result := tw.NewValue(""), tw.NewValue("Nothing sent yet")
	send := func() {
		if n := utf8.RuneCountInString(password.Text()); n < 8 {
			problem.Set("At least 8 characters, this has " + strconv.Itoa(n))
			return
		}
		problem.Set("")
		result.Set("Hello " + name.Text() + "! Your note: " + note.Text())
	}
	pass := &tw.TextField{
		Controller: password, Label: "Password", ObscureText: true, MaxLength: 63, Error: problem,
		OnChanged:   func(string) { problem.Set("") },
		OnSubmitted: func(string) { send() },
	}
	mail := &tw.TextField{
		Controller: email, Label: "E-mail", MaxLength: 64, KeyboardType: tw.KeyboardEmail,
		OnSubmitted: func(string) { pass.Focus() },
	}
	return &tw.Scaffold{
		AppBar: &tw.AppBar{Title: "Form"},
		Body: &tw.Builder{Builder: func(t *tw.Theme) tw.Widget {
			return &tw.SingleChildScrollView{Child: &tw.Padding{Padding: tw.All(t.Px(24)), Child: &tw.Column{
				CrossAxisAlignment: tw.CrossAxisStretch,
				Spacing:            t.Px(24),
				Children: []tw.Widget{
					&tw.Text{Data: "Tap a field to type. The page moves so that the field stays above the keyboard."},
					&tw.TextField{
						Controller: name, Label: "Name", MaxLength: 32, TextCapitalization: tw.CapitalizeWords,
						OnSubmitted: func(string) { mail.Focus() },
					},
					mail,
					pass,
					&tw.FilledButton{Label: "Send", OnPressed: send},
					&tw.Text{Value: result},
					&tw.SizedBox{Height: t.Px(160)},
					&tw.TextField{Controller: note, Label: "A note, far down the page", TextCapitalization: tw.CapitalizeSentences},
					&tw.TextField{Label: "Website", KeyboardType: tw.KeyboardURL},
					&tw.TextField{Label: "How many", KeyboardType: tw.KeyboardNumber},
				},
			}}}
		}},
	}
}
