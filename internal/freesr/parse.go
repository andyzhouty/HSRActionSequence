// Package freesr reads the equipped builds in a FreeSR export.
package freesr

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
)

type integer int

func (i *integer) UnmarshalJSON(raw []byte) error {
	if bytes.Equal(raw, []byte("null")) {
		return nil
	}
	s, err := numericText(raw)
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("expected integer, got %q", s)
	}
	*i = integer(n)
	return nil
}

type number float64

func (n *number) UnmarshalJSON(raw []byte) error {
	s, err := numericText(raw)
	if err != nil {
		return err
	}
	value, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("expected finite number, got %q", s)
	}
	*n = number(value)
	return nil
}

func numericText(raw []byte) (string, error) {
	if raw[0] != '"' {
		return string(raw), nil
	}
	var text string
	err := json.Unmarshal(raw, &text)
	return text, err
}

type avatarData struct {
	Level     integer                    `json:"level"`
	Promotion integer                    `json:"promotion"`
	Rank      *integer                   `json:"rank"`
	Enhanced  integer                    `json:"enhanced_id"`
	Skills    map[string]json.RawMessage `json:"skills"`
}

type avatar struct {
	avatarData
	ID         integer           `json:"avatar_id"`
	Data       avatarData        `json:"data"`
	Energy     *number           `json:"sp_value"`
	Capacity   *number           `json:"sp_max"`
	Techniques []json.RawMessage `json:"techniques"`
}

type cone struct {
	Wearer    integer `json:"equip_avatar"`
	ID        integer `json:"item_id"`
	Level     integer `json:"level"`
	Promotion integer `json:"promotion"`
	Rank      integer `json:"rank"`
}

type substat struct {
	ID    integer  `json:"sub_affix_id"`
	Affix integer  `json:"affix_id"`
	Count *integer `json:"count"`
	Step  *integer `json:"step"`
}

type relic struct {
	Wearer      integer  `json:"equip_avatar"`
	WearerCamel integer  `json:"equipAvatar"`
	Item        integer  `json:"item_id"`
	RelicID     integer  `json:"relic_id"`
	ID          integer  `json:"id"`
	Set         integer  `json:"set_id"`
	RelicSet    integer  `json:"relic_set_id"`
	Slot        integer  `json:"slot"`
	Level       *integer `json:"level"`
	MainID      integer  `json:"main_affix_id"`
	Main        struct {
		ID integer `json:"affix_id"`
	} `json:"main_affix"`
	Subs    []substat `json:"sub_affixes"`
	SubList []substat `json:"sub_affix_list"`
}

type export struct {
	Avatars json.RawMessage `json:"avatars"`
	Cones   []cone          `json:"lightcones"`
	Relics  []relic         `json:"relics"`
}

func readAvatars(value json.RawMessage) ([]avatar, error) {
	switch {
	case len(value) == 0:
		return nil, fmt.Errorf("missing avatars")
	case value[0] == '[':
		var result []avatar
		err := json.Unmarshal(value, &result)
		return result, err
	case value[0] == '{':
		var byID map[string]avatar
		if err := json.Unmarshal(value, &byID); err != nil {
			return nil, err
		}
		result := make([]avatar, 0, len(byID))
		for id, a := range byID {
			if a.ID == 0 {
				n, err := strconv.Atoi(id)
				if err != nil {
					return nil, fmt.Errorf("invalid avatar ID %q", id)
				}
				a.ID = integer(n)
			}
			result = append(result, a)
		}
		return result, nil
	default:
		return nil, fmt.Errorf("avatars must be an object or array")
	}
}

func first(values ...integer) int {
	for _, value := range values {
		if value != 0 {
			return int(value)
		}
	}
	return 0
}

func decode(reader io.Reader, target any) error {
	value, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	return json.Unmarshal(bytes.TrimPrefix(value, []byte{0xef, 0xbb, 0xbf}), target)
}

func skillLevel(raw json.RawMessage) (int, error) {
	if len(raw) == 0 {
		return 0, nil
	}
	var n integer
	if raw[0] == '{' {
		var item struct {
			Level integer `json:"level"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return 0, err
		}
		n = item.Level
	} else if err := json.Unmarshal(raw, &n); err != nil {
		return 0, err
	}
	return int(n), nil
}
