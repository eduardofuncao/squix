package explorer

import (
	tea "charm.land/bubbletea/v2"
)

func Render(model Model) (Model, error) {
	p := tea.NewProgram(model)
	finalModel, err := p.Run()
	if err != nil {
		return model, err
	}
	return finalModel.(Model), nil
}
