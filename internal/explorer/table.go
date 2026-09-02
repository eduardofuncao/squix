package explorer

import "github.com/eduardofuncao/squix/internal/tuiio"

func Render(model Model) (Model, error) {
	finalModel, err := tuiio.RunProgram("explore", model)
	if err != nil {
		return model, err
	}
	return finalModel.(Model), nil
}
