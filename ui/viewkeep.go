package ui

// A form's screen is drawn once it is settled and its last view stays. bubbletea v2.1
// draws huh's empty view of a finished form on exit, racing the program's end, and draws the form before
// the terminal's size arrives and after: under load the menu was erased on one run and kept on the next,
// or a row short. bubbletea v2.0.2 drew the same screen every time, so this does.
// huh's view hook runs before the content is set, so the form is run by a model of ours.

import (
	"errors"
	"fmt"
	"reflect"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

// hasOutput is whether an output was set on f. huh has no getter; a huh that renames the field reads as none.
func hasOutput(f *huh.Form) bool {
	v := reflect.ValueOf(f).Elem().FieldByName("output")
	return v.Kind() == reflect.Interface && !v.IsNil()
}

// runKept runs f as huh's Run does, with its last screen left in place. A plain form is huh's own.
func (s *Session) runKept(f *huh.Form) (result error) {
	defer s.lendTerminal()() // a question takes the terminal as found, and a hold takes it back after
	if s.Accessible() {
		if terminalGone(s.inR()) {
			return errTerminalGone
		}
		if s.leftBehind() {
			return huh.ErrUserAborted
		}
		in, end := s.lineInput() // a password is read from the descriptor, past the filter below
		defer func() {           // the layer ends on a panic too, and the terminal is put back
			if gone := end(); gone != nil {
				result = gone // huh takes the end of the input for the answer it has
			}
		}()
		if d, ok := in.(fder); ok && isTerminal(in) {
			p := s.plainInput(in, d.Fd())
			if s.out != nil || !hasOutput(f) { // a caller's own output stays, and a line left behind is not dropped there
				f = f.WithOutput(formOut{p, s.outW()})
			}
			return s.askPlain(p, func() error { return runForm(f.WithInput(p)) })
		}
		return runForm(f.WithInput(dropReplies(in)))
	}
	// tea.Quit renders once more on a cancel, tea.Interrupt does not.
	f.SubmitCmd, f.CancelCmd = tea.Quit, tea.Quit
	out := s.out
	opts := []tea.ProgramOption{s.teaBase(), tea.WithOutput(s.errW())}
	if out != nil {
		opts[1] = tea.WithOutput(out)
	}
	if s.in != nil {
		opts = append(opts, tea.WithInput(s.in))
	}
	_, err := s.runProgram(tea.NewProgram(&keptModel{form: f}, opts...))
	// Only a submitted form was answered: SIGTERM quits the program with no error and the form as it stood.
	if errors.Is(err, tea.ErrInterrupted) || (err == nil && f.State != huh.StateCompleted) {
		return huh.ErrUserAborted
	}
	return err
}

// runForm is f.Run, with the same text and the same errors.Is as huh's.
func runForm(f *huh.Form) error {
	if err := f.Run(); err != nil {
		return fmt.Errorf("%w", err)
	}
	return nil
}

// runCut is ask, which reads a plainInput: a question cut in it is huh.ErrUserAborted. Any other panic goes on as it
// was.
func runCut(ask func() error) (result error) {
	defer func() {
		switch v := recover(); v.(type) {
		case nil:
		case cutQuestion:
			result = huh.ErrUserAborted
		default:
			panic(v) //nolint:forbidigo // not ours: a fault in huh or in a caller's validator
		}
	}()
	return ask()
}

// keptModel is the program's model: a pointer, so what it remembers outlives each Update.
type keptModel struct {
	form  *huh.Form
	sized bool
	last  string
}

func (k *keptModel) Init() tea.Cmd { return k.form.Init() }

func (k *keptModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.WindowSizeMsg); ok {
		k.sized = true
	}
	_, cmd := k.form.Update(msg)
	return k, cmd
}

func (k *keptModel) View() tea.View {
	if s := k.form.View(); k.sized && s != "" {
		k.last = s + "\n" // the renderer erases the screen's last row on exit: an empty one is the closing word's
	}
	v := tea.NewView(k.last)
	v.ReportFocus = true
	return v
}
