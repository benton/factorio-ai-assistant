package blueprint

import "encoding/json"

// ControlBehavior is an entity's circuit settings. Keys not modelled here
// stay in Extra, so a read then write keeps them.
type ControlBehavior struct {
	Decider                 *DeciderConditions         `json:"decider_conditions,omitempty"`
	Arithmetic              *ArithmeticConditions      `json:"arithmetic_conditions,omitempty"`
	Sections                *LogisticSections          `json:"sections,omitempty"`
	CircuitCondition        *Condition                 `json:"circuit_condition,omitempty"`
	CircuitEnabled          *bool                      `json:"circuit_enabled,omitempty"`
	CircuitConditionEnabled *bool                      `json:"circuit_condition_enabled,omitempty"`
	Extra                   map[string]json.RawMessage `json:"-"`
}

func (c *ControlBehavior) UnmarshalJSON(data []byte) error {
	type alias ControlBehavior
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*c = ControlBehavior(a)
	c.Extra = extra
	return nil
}

func (c ControlBehavior) MarshalJSON() ([]byte, error) {
	type alias ControlBehavior
	return marshalWithExtra(alias(c), c.Extra)
}

// Networks selects which circuit networks a signal is read from.
type Networks struct {
	Red   *bool `json:"red,omitempty"`
	Green *bool `json:"green,omitempty"`
}

// Condition is one comparison. The game omits defaults: comparator "<",
// constant 0, compare_type "or".
type Condition struct {
	FirstSignal          *SignalID                  `json:"first_signal,omitempty"`
	SecondSignal         *SignalID                  `json:"second_signal,omitempty"`
	Constant             *int                       `json:"constant,omitempty"`
	Comparator           string                     `json:"comparator,omitempty"`
	CompareType          string                     `json:"compare_type,omitempty"`
	FirstSignalNetworks  *Networks                  `json:"first_signal_networks,omitempty"`
	SecondSignalNetworks *Networks                  `json:"second_signal_networks,omitempty"`
	Extra                map[string]json.RawMessage `json:"-"`
}

func (c *Condition) UnmarshalJSON(data []byte) error {
	type alias Condition
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*c = Condition(a)
	c.Extra = extra
	return nil
}

func (c Condition) MarshalJSON() ([]byte, error) {
	type alias Condition
	return marshalWithExtra(alias(c), c.Extra)
}

// DeciderConditions holds a decider combinator's conditions and outputs.
// ElseOutputs is a pointer so an exported empty list survives a round trip.
type DeciderConditions struct {
	Conditions  []Condition                `json:"conditions,omitempty"`
	Outputs     []DeciderOutput            `json:"outputs,omitempty"`
	ElseOutputs *[]DeciderOutput           `json:"else_outputs,omitempty"`
	Extra       map[string]json.RawMessage `json:"-"`
}

func (d *DeciderConditions) UnmarshalJSON(data []byte) error {
	type alias DeciderConditions
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*d = DeciderConditions(a)
	d.Extra = extra
	return nil
}

func (d DeciderConditions) MarshalJSON() ([]byte, error) {
	type alias DeciderConditions
	return marshalWithExtra(alias(d), d.Extra)
}

// DeciderOutput is one decider output. CopyCountFromInput defaults to true,
// Constant to 1.
type DeciderOutput struct {
	Signal             *SignalID                  `json:"signal,omitempty"`
	CopyCountFromInput *bool                      `json:"copy_count_from_input,omitempty"`
	Constant           *int                       `json:"constant,omitempty"`
	Networks           *Networks                  `json:"networks,omitempty"`
	Extra              map[string]json.RawMessage `json:"-"`
}

func (o *DeciderOutput) UnmarshalJSON(data []byte) error {
	type alias DeciderOutput
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*o = DeciderOutput(a)
	o.Extra = extra
	return nil
}

func (o DeciderOutput) MarshalJSON() ([]byte, error) {
	type alias DeciderOutput
	return marshalWithExtra(alias(o), o.Extra)
}

// ArithmeticConditions is an arithmetic combinator's operation. Operation
// defaults to "*", constants to 0.
type ArithmeticConditions struct {
	FirstSignal          *SignalID                  `json:"first_signal,omitempty"`
	SecondSignal         *SignalID                  `json:"second_signal,omitempty"`
	FirstConstant        *int                       `json:"first_constant,omitempty"`
	SecondConstant       *int                       `json:"second_constant,omitempty"`
	Operation            string                     `json:"operation,omitempty"`
	OutputSignal         *SignalID                  `json:"output_signal,omitempty"`
	FirstSignalNetworks  *Networks                  `json:"first_signal_networks,omitempty"`
	SecondSignalNetworks *Networks                  `json:"second_signal_networks,omitempty"`
	Extra                map[string]json.RawMessage `json:"-"`
}

func (a *ArithmeticConditions) UnmarshalJSON(data []byte) error {
	type alias ArithmeticConditions
	var x alias
	extra, err := unmarshalWithExtra(data, &x)
	if err != nil {
		return err
	}
	*a = ArithmeticConditions(x)
	a.Extra = extra
	return nil
}

func (a ArithmeticConditions) MarshalJSON() ([]byte, error) {
	type alias ArithmeticConditions
	return marshalWithExtra(alias(a), a.Extra)
}

// ItemFilter is one inserter, splitter or loader filter slot.
type ItemFilter struct {
	Index      int                        `json:"index"`
	Name       string                     `json:"name,omitempty"`
	Quality    string                     `json:"quality,omitempty"`
	Comparator string                     `json:"comparator,omitempty"`
	Extra      map[string]json.RawMessage `json:"-"`
}

func (f *ItemFilter) UnmarshalJSON(data []byte) error {
	type alias ItemFilter
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*f = ItemFilter(a)
	f.Extra = extra
	return nil
}

func (f ItemFilter) MarshalJSON() ([]byte, error) {
	type alias ItemFilter
	return marshalWithExtra(alias(f), f.Extra)
}
