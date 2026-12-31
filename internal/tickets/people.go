package tickets

import (
	"slices"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// userOptions lists the active users with the role, or everybody if it is empty.
// The value is the user name. If two accounts of different types share it, the
// type stands in front, e.g. domain:hans.meier.
func userOptions(tx *store.Tx, role model.Role, l texts.Language) ([]Option, error) {
	people, err := people(tx, l)
	var list []Option
	for _, person := range people {
		if role == "" || person.user.Has(role) {
			list = append(list, person.Option)
		}
	}
	return list, err
}

// findUser returns the person behind a value from userOptions.
func findUser(tx *store.Tx, value string) (model.User, error) {
	people, err := people(tx, texts.Current())
	if err != nil {
		return model.User{}, err
	}
	for _, person := range people {
		if person.Value == value {
			return person.user, nil
		}
	}
	return model.User{}, store.ErrNotFound
}

type person struct {
	Option
	user model.User
}

func people(tx *store.Tx, l texts.Language) (list []person, err error) {
	users, err := tx.Users.Find(nil)
	users = slices.DeleteFunc(users, func(user model.User) bool { return !user.MayEnter() || user.LinkedTo != 0 }) // the domain account stands for the person
	count := map[string]int{}
	for _, user := range users {
		count[user.Username]++
	}
	for _, user := range users {
		option := Option{user.Username, user.Name}
		if count[user.Username] > 1 {
			option = Option{string(user.Type) + ":" + user.Username, user.Name + " (" + user.Type.Label().In(l) + ")"}
		}
		list = append(list, person{option, user})
	}
	return list, err
}
