// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package main

import (
    "errors"

    "github.com/bilus/bennu"
)

type Thermostat struct {
    Temperature int

    // read returns the temperature for the page's route.
    read func(p bennu.Params) (int, error)
}

// OnMount reads the temperature with the function of the page's route.
func (t *Thermostat) OnMount(_ bennu.Ctx, p bennu.Params) (err error) {
    t.Temperature, err = t.read(p)
    return err
}

func thermostatFactory() (*Thermostat, error) {
    return &Thermostat{read: func(bennu.Params) (int, error) { return 70, nil }}, nil
}

func (t *Thermostat) IncTemperature(lv bennu.Ctx) {
    t.Temperature++
}

func (t *Thermostat) SetTemperature(lv bennu.Ctx, degrees int) {
    t.Temperature = degrees
}

func houseThermostatFactory() (*Thermostat, error) {
    return &Thermostat{read: readHouse}, nil
}

func readHouse(p bennu.Params) (int, error) {
    house := p.PathValue("house")
    return getHouseReading(house), nil
}

func userThermostatFactory() (*Thermostat, error) {
    return &Thermostat{read: readUser}, nil
}

func readUser(p bennu.Params) (int, error) {
    userID := p.Session("user")
    if userID == "" {
        return 0, errors.New("not signed in")
    }
    return getUserReading(userID), nil
}

func userHouseThermostatFactory() (*Thermostat, error) {
    return &Thermostat{read: readUserHouse}, nil
}

func readUserHouse(p bennu.Params) (int, error) {
    userID := p.Session("user")
    if userID == "" {
        return 0, errors.New("not signed in")
    }
    house := p.PathValue("house")
    return getUserHouseReading(userID, house), nil
}
