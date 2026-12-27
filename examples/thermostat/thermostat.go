// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package main

import (
    "errors"

    "github.com/bilus/bennu"
)

type Thermostat struct {
    Temperature int
}

func mountThermostat(bennu.Params) (*Thermostat, error) {
    return &Thermostat{Temperature: 70}, nil
}

func (t *Thermostat) IncTemperature(lv bennu.Ctx) {
    t.Temperature++
}

func (t *Thermostat) SetTemperature(lv bennu.Ctx, degrees int) {
    t.Temperature = degrees
}

func mountHouseThermostat(p bennu.Params) (*Thermostat, error) {
    house := p.PathValue("house")
    return &Thermostat{Temperature: getHouseReading(house)}, nil
}

func mountUserThermostat(p bennu.Params) (*Thermostat, error) {
    userID := p.Session("user")
    if userID == "" {
        return nil, errors.New("not signed in")
    }
    return &Thermostat{Temperature: getUserReading(userID)}, nil
}

func mountUserHouseThermostat(p bennu.Params) (*Thermostat, error) {
    userID := p.Session("user")
    if userID == "" {
        return nil, errors.New("not signed in")
    }
    house := p.PathValue("house")
    return &Thermostat{Temperature: getUserHouseReading(userID, house)}, nil
}
