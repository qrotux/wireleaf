package corpus

import (
	"reflect"
	"slices"
	"time"
)

type NamedS string
type NamedL []string

// NullOnly declares a schema that admits null alone.
type NullOnly struct{}

func (NullOnly) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"null"}`), nil }

type T1_minimum_Str_ struct {
	V string `json:"v" minimum:"1"`
}
type T2_minimum_Int_ struct {
	V int `json:"v" minimum:"1"`
}
type T3_minimum_Flt_ struct {
	V float64 `json:"v" minimum:"1"`
}
type T4_minimum_Bool_ struct {
	V bool `json:"v" minimum:"1"`
}
type T5_minimum_SStr_ struct {
	V []string `json:"v" minimum:"1"`
}
type T6_minimum_SStr_items struct {
	V []string `json:"v" items.minimum:"1"`
}
type T7_minimum_SInt_ struct {
	V []int `json:"v" minimum:"1"`
}
type T8_minimum_SInt_items struct {
	V []int `json:"v" items.minimum:"1"`
}
type T9_minimum_MInt_ struct {
	V map[string]int `json:"v" minimum:"1"`
}
type T10_minimum_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.minimum:"1"`
}
type T11_minimum_PStr_ struct {
	V *string `json:"v" minimum:"1"`
}
type T12_minimum_NStr_ struct {
	V NamedS `json:"v" minimum:"1"`
}
type T13_minimum_NList_ struct {
	V NamedL `json:"v" minimum:"1"`
}
type T14_minimum_NList_items struct {
	V NamedL `json:"v" items.minimum:"1"`
}
type T15_minimum_Tm_ struct {
	V time.Time `json:"v" minimum:"1"`
}
type T16_maximum_Str_ struct {
	V string `json:"v" maximum:"9"`
}
type T17_maximum_Int_ struct {
	V int `json:"v" maximum:"9"`
}
type T18_maximum_Flt_ struct {
	V float64 `json:"v" maximum:"9"`
}
type T19_maximum_Bool_ struct {
	V bool `json:"v" maximum:"9"`
}
type T20_maximum_SStr_ struct {
	V []string `json:"v" maximum:"9"`
}
type T21_maximum_SStr_items struct {
	V []string `json:"v" items.maximum:"9"`
}
type T22_maximum_SInt_ struct {
	V []int `json:"v" maximum:"9"`
}
type T23_maximum_SInt_items struct {
	V []int `json:"v" items.maximum:"9"`
}
type T24_maximum_MInt_ struct {
	V map[string]int `json:"v" maximum:"9"`
}
type T25_maximum_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.maximum:"9"`
}
type T26_maximum_PStr_ struct {
	V *string `json:"v" maximum:"9"`
}
type T27_maximum_NStr_ struct {
	V NamedS `json:"v" maximum:"9"`
}
type T28_maximum_NList_ struct {
	V NamedL `json:"v" maximum:"9"`
}
type T29_maximum_NList_items struct {
	V NamedL `json:"v" items.maximum:"9"`
}
type T30_maximum_Tm_ struct {
	V time.Time `json:"v" maximum:"9"`
}
type T31_exclusiveMinimum_Str_ struct {
	V string `json:"v" exclusiveMinimum:"1"`
}
type T32_exclusiveMinimum_Int_ struct {
	V int `json:"v" exclusiveMinimum:"1"`
}
type T33_exclusiveMinimum_Flt_ struct {
	V float64 `json:"v" exclusiveMinimum:"1"`
}
type T34_exclusiveMinimum_Bool_ struct {
	V bool `json:"v" exclusiveMinimum:"1"`
}
type T35_exclusiveMinimum_SStr_ struct {
	V []string `json:"v" exclusiveMinimum:"1"`
}
type T36_exclusiveMinimum_SStr_items struct {
	V []string `json:"v" items.exclusiveMinimum:"1"`
}
type T37_exclusiveMinimum_SInt_ struct {
	V []int `json:"v" exclusiveMinimum:"1"`
}
type T38_exclusiveMinimum_SInt_items struct {
	V []int `json:"v" items.exclusiveMinimum:"1"`
}
type T39_exclusiveMinimum_MInt_ struct {
	V map[string]int `json:"v" exclusiveMinimum:"1"`
}
type T40_exclusiveMinimum_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.exclusiveMinimum:"1"`
}
type T41_exclusiveMinimum_PStr_ struct {
	V *string `json:"v" exclusiveMinimum:"1"`
}
type T42_exclusiveMinimum_NStr_ struct {
	V NamedS `json:"v" exclusiveMinimum:"1"`
}
type T43_exclusiveMinimum_NList_ struct {
	V NamedL `json:"v" exclusiveMinimum:"1"`
}
type T44_exclusiveMinimum_NList_items struct {
	V NamedL `json:"v" items.exclusiveMinimum:"1"`
}
type T45_exclusiveMinimum_Tm_ struct {
	V time.Time `json:"v" exclusiveMinimum:"1"`
}
type T46_exclusiveMaximum_Str_ struct {
	V string `json:"v" exclusiveMaximum:"9"`
}
type T47_exclusiveMaximum_Int_ struct {
	V int `json:"v" exclusiveMaximum:"9"`
}
type T48_exclusiveMaximum_Flt_ struct {
	V float64 `json:"v" exclusiveMaximum:"9"`
}
type T49_exclusiveMaximum_Bool_ struct {
	V bool `json:"v" exclusiveMaximum:"9"`
}
type T50_exclusiveMaximum_SStr_ struct {
	V []string `json:"v" exclusiveMaximum:"9"`
}
type T51_exclusiveMaximum_SStr_items struct {
	V []string `json:"v" items.exclusiveMaximum:"9"`
}
type T52_exclusiveMaximum_SInt_ struct {
	V []int `json:"v" exclusiveMaximum:"9"`
}
type T53_exclusiveMaximum_SInt_items struct {
	V []int `json:"v" items.exclusiveMaximum:"9"`
}
type T54_exclusiveMaximum_MInt_ struct {
	V map[string]int `json:"v" exclusiveMaximum:"9"`
}
type T55_exclusiveMaximum_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.exclusiveMaximum:"9"`
}
type T56_exclusiveMaximum_PStr_ struct {
	V *string `json:"v" exclusiveMaximum:"9"`
}
type T57_exclusiveMaximum_NStr_ struct {
	V NamedS `json:"v" exclusiveMaximum:"9"`
}
type T58_exclusiveMaximum_NList_ struct {
	V NamedL `json:"v" exclusiveMaximum:"9"`
}
type T59_exclusiveMaximum_NList_items struct {
	V NamedL `json:"v" items.exclusiveMaximum:"9"`
}
type T60_exclusiveMaximum_Tm_ struct {
	V time.Time `json:"v" exclusiveMaximum:"9"`
}
type T61_multipleOf_Str_ struct {
	V string `json:"v" multipleOf:"2"`
}
type T62_multipleOf_Int_ struct {
	V int `json:"v" multipleOf:"2"`
}
type T63_multipleOf_Flt_ struct {
	V float64 `json:"v" multipleOf:"2"`
}
type T64_multipleOf_Bool_ struct {
	V bool `json:"v" multipleOf:"2"`
}
type T65_multipleOf_SStr_ struct {
	V []string `json:"v" multipleOf:"2"`
}
type T66_multipleOf_SStr_items struct {
	V []string `json:"v" items.multipleOf:"2"`
}
type T67_multipleOf_SInt_ struct {
	V []int `json:"v" multipleOf:"2"`
}
type T68_multipleOf_SInt_items struct {
	V []int `json:"v" items.multipleOf:"2"`
}
type T69_multipleOf_MInt_ struct {
	V map[string]int `json:"v" multipleOf:"2"`
}
type T70_multipleOf_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.multipleOf:"2"`
}
type T71_multipleOf_PStr_ struct {
	V *string `json:"v" multipleOf:"2"`
}
type T72_multipleOf_NStr_ struct {
	V NamedS `json:"v" multipleOf:"2"`
}
type T73_multipleOf_NList_ struct {
	V NamedL `json:"v" multipleOf:"2"`
}
type T74_multipleOf_NList_items struct {
	V NamedL `json:"v" items.multipleOf:"2"`
}
type T75_multipleOf_Tm_ struct {
	V time.Time `json:"v" multipleOf:"2"`
}
type T76_minLength_Str_ struct {
	V string `json:"v" minLength:"1"`
}
type T77_minLength_Int_ struct {
	V int `json:"v" minLength:"1"`
}
type T78_minLength_Flt_ struct {
	V float64 `json:"v" minLength:"1"`
}
type T79_minLength_Bool_ struct {
	V bool `json:"v" minLength:"1"`
}
type T80_minLength_SStr_ struct {
	V []string `json:"v" minLength:"1"`
}
type T81_minLength_SStr_items struct {
	V []string `json:"v" items.minLength:"1"`
}
type T82_minLength_SInt_ struct {
	V []int `json:"v" minLength:"1"`
}
type T83_minLength_SInt_items struct {
	V []int `json:"v" items.minLength:"1"`
}
type T84_minLength_MInt_ struct {
	V map[string]int `json:"v" minLength:"1"`
}
type T85_minLength_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.minLength:"1"`
}
type T86_minLength_PStr_ struct {
	V *string `json:"v" minLength:"1"`
}
type T87_minLength_NStr_ struct {
	V NamedS `json:"v" minLength:"1"`
}
type T88_minLength_NList_ struct {
	V NamedL `json:"v" minLength:"1"`
}
type T89_minLength_NList_items struct {
	V NamedL `json:"v" items.minLength:"1"`
}
type T90_minLength_Tm_ struct {
	V time.Time `json:"v" minLength:"1"`
}
type T91_maxLength_Str_ struct {
	V string `json:"v" maxLength:"9"`
}
type T92_maxLength_Int_ struct {
	V int `json:"v" maxLength:"9"`
}
type T93_maxLength_Flt_ struct {
	V float64 `json:"v" maxLength:"9"`
}
type T94_maxLength_Bool_ struct {
	V bool `json:"v" maxLength:"9"`
}
type T95_maxLength_SStr_ struct {
	V []string `json:"v" maxLength:"9"`
}
type T96_maxLength_SStr_items struct {
	V []string `json:"v" items.maxLength:"9"`
}
type T97_maxLength_SInt_ struct {
	V []int `json:"v" maxLength:"9"`
}
type T98_maxLength_SInt_items struct {
	V []int `json:"v" items.maxLength:"9"`
}
type T99_maxLength_MInt_ struct {
	V map[string]int `json:"v" maxLength:"9"`
}
type T100_maxLength_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.maxLength:"9"`
}
type T101_maxLength_PStr_ struct {
	V *string `json:"v" maxLength:"9"`
}
type T102_maxLength_NStr_ struct {
	V NamedS `json:"v" maxLength:"9"`
}
type T103_maxLength_NList_ struct {
	V NamedL `json:"v" maxLength:"9"`
}
type T104_maxLength_NList_items struct {
	V NamedL `json:"v" items.maxLength:"9"`
}
type T105_maxLength_Tm_ struct {
	V time.Time `json:"v" maxLength:"9"`
}
type T106_pattern_Str_ struct {
	V string `json:"v" pattern:"^a"`
}
type T107_pattern_Int_ struct {
	V int `json:"v" pattern:"^a"`
}
type T108_pattern_Flt_ struct {
	V float64 `json:"v" pattern:"^a"`
}
type T109_pattern_Bool_ struct {
	V bool `json:"v" pattern:"^a"`
}
type T110_pattern_SStr_ struct {
	V []string `json:"v" pattern:"^a"`
}
type T111_pattern_SStr_items struct {
	V []string `json:"v" items.pattern:"^a"`
}
type T112_pattern_SInt_ struct {
	V []int `json:"v" pattern:"^a"`
}
type T113_pattern_SInt_items struct {
	V []int `json:"v" items.pattern:"^a"`
}
type T114_pattern_MInt_ struct {
	V map[string]int `json:"v" pattern:"^a"`
}
type T115_pattern_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.pattern:"^a"`
}
type T116_pattern_PStr_ struct {
	V *string `json:"v" pattern:"^a"`
}
type T117_pattern_NStr_ struct {
	V NamedS `json:"v" pattern:"^a"`
}
type T118_pattern_NList_ struct {
	V NamedL `json:"v" pattern:"^a"`
}
type T119_pattern_NList_items struct {
	V NamedL `json:"v" items.pattern:"^a"`
}
type T120_pattern_Tm_ struct {
	V time.Time `json:"v" pattern:"^a"`
}
type T121_format_Str_ struct {
	V string `json:"v" format:"email"`
}
type T122_format_Int_ struct {
	V int `json:"v" format:"email"`
}
type T123_format_Flt_ struct {
	V float64 `json:"v" format:"email"`
}
type T124_format_Bool_ struct {
	V bool `json:"v" format:"email"`
}
type T125_format_SStr_ struct {
	V []string `json:"v" format:"email"`
}
type T126_format_SStr_items struct {
	V []string `json:"v" items.format:"email"`
}
type T127_format_SInt_ struct {
	V []int `json:"v" format:"email"`
}
type T128_format_SInt_items struct {
	V []int `json:"v" items.format:"email"`
}
type T129_format_MInt_ struct {
	V map[string]int `json:"v" format:"email"`
}
type T130_format_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.format:"email"`
}
type T131_format_PStr_ struct {
	V *string `json:"v" format:"email"`
}
type T132_format_NStr_ struct {
	V NamedS `json:"v" format:"email"`
}
type T133_format_NList_ struct {
	V NamedL `json:"v" format:"email"`
}
type T134_format_NList_items struct {
	V NamedL `json:"v" items.format:"email"`
}
type T135_format_Tm_ struct {
	V time.Time `json:"v" format:"email"`
}
type T136_title_Str_ struct {
	V string `json:"v" title:"T"`
}
type T137_title_Int_ struct {
	V int `json:"v" title:"T"`
}
type T138_title_Flt_ struct {
	V float64 `json:"v" title:"T"`
}
type T139_title_Bool_ struct {
	V bool `json:"v" title:"T"`
}
type T140_title_SStr_ struct {
	V []string `json:"v" title:"T"`
}
type T141_title_SStr_items struct {
	V []string `json:"v" items.title:"T"`
}
type T142_title_SInt_ struct {
	V []int `json:"v" title:"T"`
}
type T143_title_SInt_items struct {
	V []int `json:"v" items.title:"T"`
}
type T144_title_MInt_ struct {
	V map[string]int `json:"v" title:"T"`
}
type T145_title_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.title:"T"`
}
type T146_title_PStr_ struct {
	V *string `json:"v" title:"T"`
}
type T147_title_NStr_ struct {
	V NamedS `json:"v" title:"T"`
}
type T148_title_NList_ struct {
	V NamedL `json:"v" title:"T"`
}
type T149_title_NList_items struct {
	V NamedL `json:"v" items.title:"T"`
}
type T150_title_Tm_ struct {
	V time.Time `json:"v" title:"T"`
}
type T151_description_Str_ struct {
	V string `json:"v" description:"D"`
}
type T152_description_Int_ struct {
	V int `json:"v" description:"D"`
}
type T153_description_Flt_ struct {
	V float64 `json:"v" description:"D"`
}
type T154_description_Bool_ struct {
	V bool `json:"v" description:"D"`
}
type T155_description_SStr_ struct {
	V []string `json:"v" description:"D"`
}
type T156_description_SStr_items struct {
	V []string `json:"v" items.description:"D"`
}
type T157_description_SInt_ struct {
	V []int `json:"v" description:"D"`
}
type T158_description_SInt_items struct {
	V []int `json:"v" items.description:"D"`
}
type T159_description_MInt_ struct {
	V map[string]int `json:"v" description:"D"`
}
type T160_description_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.description:"D"`
}
type T161_description_PStr_ struct {
	V *string `json:"v" description:"D"`
}
type T162_description_NStr_ struct {
	V NamedS `json:"v" description:"D"`
}
type T163_description_NList_ struct {
	V NamedL `json:"v" description:"D"`
}
type T164_description_NList_items struct {
	V NamedL `json:"v" items.description:"D"`
}
type T165_description_Tm_ struct {
	V time.Time `json:"v" description:"D"`
}
type T166_doc_Str_ struct {
	V string `json:"v" doc:"D"`
}
type T167_doc_Int_ struct {
	V int `json:"v" doc:"D"`
}
type T168_doc_Flt_ struct {
	V float64 `json:"v" doc:"D"`
}
type T169_doc_Bool_ struct {
	V bool `json:"v" doc:"D"`
}
type T170_doc_SStr_ struct {
	V []string `json:"v" doc:"D"`
}
type T171_doc_SStr_items struct {
	V []string `json:"v" items.doc:"D"`
}
type T172_doc_SInt_ struct {
	V []int `json:"v" doc:"D"`
}
type T173_doc_SInt_items struct {
	V []int `json:"v" items.doc:"D"`
}
type T174_doc_MInt_ struct {
	V map[string]int `json:"v" doc:"D"`
}
type T175_doc_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.doc:"D"`
}
type T176_doc_PStr_ struct {
	V *string `json:"v" doc:"D"`
}
type T177_doc_NStr_ struct {
	V NamedS `json:"v" doc:"D"`
}
type T178_doc_NList_ struct {
	V NamedL `json:"v" doc:"D"`
}
type T179_doc_NList_items struct {
	V NamedL `json:"v" items.doc:"D"`
}
type T180_doc_Tm_ struct {
	V time.Time `json:"v" doc:"D"`
}
type T181_enum_Str_ struct {
	V string `json:"v" enum:"a,b"`
}
type T182_enum_Int_ struct {
	V int `json:"v" enum:"1,2"`
}
type T183_enum_Flt_ struct {
	V float64 `json:"v" enum:"1.5,2.5"`
}
type T184_enum_Bool_ struct {
	V bool `json:"v" enum:"true,false"`
}
type T185_enum_SStr_ struct {
	V []string `json:"v" enum:"a,b"`
}
type T186_enum_SStr_items struct {
	V []string `json:"v" items.enum:"a,b"`
}
type T187_enum_SInt_ struct {
	V []int `json:"v" enum:"1,2"`
}
type T188_enum_SInt_items struct {
	V []int `json:"v" items.enum:"1,2"`
}
type T189_enum_MInt_ struct {
	V map[string]int `json:"v" enum:"1,2"`
}
type T190_enum_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.enum:"1,2"`
}
type T191_enum_PStr_ struct {
	V *string `json:"v" enum:"a,b"`
}
type T192_enum_NStr_ struct {
	V NamedS `json:"v" enum:"a,b"`
}
type T193_enum_NList_ struct {
	V NamedL `json:"v" enum:"a,b"`
}
type T194_enum_NList_items struct {
	V NamedL `json:"v" items.enum:"a,b"`
}
type T195_enum_Tm_ struct {
	V time.Time `json:"v" enum:"a,b"`
}
type T196_const_Str_ struct {
	V string `json:"v" const:"a"`
}
type T197_const_Int_ struct {
	V int `json:"v" const:"1"`
}
type T198_const_Flt_ struct {
	V float64 `json:"v" const:"1.5"`
}
type T199_const_Bool_ struct {
	V bool `json:"v" const:"true"`
}
type T200_const_SStr_ struct {
	V []string `json:"v" const:"a"`
}
type T201_const_SStr_items struct {
	V []string `json:"v" items.const:"a"`
}
type T202_const_SInt_ struct {
	V []int `json:"v" const:"1"`
}
type T203_const_SInt_items struct {
	V []int `json:"v" items.const:"1"`
}
type T204_const_MInt_ struct {
	V map[string]int `json:"v" const:"1"`
}
type T205_const_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.const:"1"`
}
type T206_const_PStr_ struct {
	V *string `json:"v" const:"a"`
}
type T207_const_NStr_ struct {
	V NamedS `json:"v" const:"a"`
}
type T208_const_NList_ struct {
	V NamedL `json:"v" const:"a"`
}
type T209_const_NList_items struct {
	V NamedL `json:"v" items.const:"a"`
}
type T210_const_Tm_ struct {
	V time.Time `json:"v" const:"a"`
}
type T211_default_Str_ struct {
	V string `json:"v" default:"a"`
}
type T212_default_Int_ struct {
	V int `json:"v" default:"1"`
}
type T213_default_Flt_ struct {
	V float64 `json:"v" default:"1.5"`
}
type T214_default_Bool_ struct {
	V bool `json:"v" default:"true"`
}
type T215_default_SStr_ struct {
	V []string `json:"v" default:"a"`
}
type T216_default_SStr_items struct {
	V []string `json:"v" items.default:"a"`
}
type T217_default_SInt_ struct {
	V []int `json:"v" default:"1"`
}
type T218_default_SInt_items struct {
	V []int `json:"v" items.default:"1"`
}
type T219_default_MInt_ struct {
	V map[string]int `json:"v" default:"1"`
}
type T220_default_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.default:"1"`
}
type T221_default_PStr_ struct {
	V *string `json:"v" default:"a"`
}
type T222_default_NStr_ struct {
	V NamedS `json:"v" default:"a"`
}
type T223_default_NList_ struct {
	V NamedL `json:"v" default:"a"`
}
type T224_default_NList_items struct {
	V NamedL `json:"v" items.default:"a"`
}
type T225_default_Tm_ struct {
	V time.Time `json:"v" default:"a"`
}
type T226_example_Str_ struct {
	V string `json:"v" example:"a"`
}
type T227_example_Int_ struct {
	V int `json:"v" example:"1"`
}
type T228_example_Flt_ struct {
	V float64 `json:"v" example:"1.5"`
}
type T229_example_Bool_ struct {
	V bool `json:"v" example:"true"`
}
type T230_example_SStr_ struct {
	V []string `json:"v" example:"a"`
}
type T231_example_SStr_items struct {
	V []string `json:"v" items.example:"a"`
}
type T232_example_SInt_ struct {
	V []int `json:"v" example:"1"`
}
type T233_example_SInt_items struct {
	V []int `json:"v" items.example:"1"`
}
type T234_example_MInt_ struct {
	V map[string]int `json:"v" example:"1"`
}
type T235_example_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.example:"1"`
}
type T236_example_PStr_ struct {
	V *string `json:"v" example:"a"`
}
type T237_example_NStr_ struct {
	V NamedS `json:"v" example:"a"`
}
type T238_example_NList_ struct {
	V NamedL `json:"v" example:"a"`
}
type T239_example_NList_items struct {
	V NamedL `json:"v" items.example:"a"`
}
type T240_example_Tm_ struct {
	V time.Time `json:"v" example:"a"`
}
type T241_examples_Str_ struct {
	V string `json:"v" examples:"[\"a\"]"`
}
type T242_examples_Int_ struct {
	V int `json:"v" examples:"[1]"`
}
type T243_examples_Flt_ struct {
	V float64 `json:"v" examples:"[1.5]"`
}
type T244_examples_Bool_ struct {
	V bool `json:"v" examples:"[true]"`
}
type T245_examples_SStr_ struct {
	V []string `json:"v" examples:"[\"a\"]"`
}
type T246_examples_SStr_items struct {
	V []string `json:"v" items.examples:"[\"a\"]"`
}
type T247_examples_SInt_ struct {
	V []int `json:"v" examples:"[1]"`
}
type T248_examples_SInt_items struct {
	V []int `json:"v" items.examples:"[1]"`
}
type T249_examples_MInt_ struct {
	V map[string]int `json:"v" examples:"[1]"`
}
type T250_examples_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.examples:"[1]"`
}
type T251_examples_PStr_ struct {
	V *string `json:"v" examples:"[\"a\"]"`
}
type T252_examples_NStr_ struct {
	V NamedS `json:"v" examples:"[\"a\"]"`
}
type T253_examples_NList_ struct {
	V NamedL `json:"v" examples:"[\"a\"]"`
}
type T254_examples_NList_items struct {
	V NamedL `json:"v" items.examples:"[\"a\"]"`
}
type T255_examples_Tm_ struct {
	V time.Time `json:"v" examples:"[\"a\"]"`
}
type T256_readOnly_Str_ struct {
	V string `json:"v" readOnly:"true"`
}
type T257_readOnly_Int_ struct {
	V int `json:"v" readOnly:"true"`
}
type T258_readOnly_Flt_ struct {
	V float64 `json:"v" readOnly:"true"`
}
type T259_readOnly_Bool_ struct {
	V bool `json:"v" readOnly:"true"`
}
type T260_readOnly_SStr_ struct {
	V []string `json:"v" readOnly:"true"`
}
type T261_readOnly_SStr_items struct {
	V []string `json:"v" items.readOnly:"true"`
}
type T262_readOnly_SInt_ struct {
	V []int `json:"v" readOnly:"true"`
}
type T263_readOnly_SInt_items struct {
	V []int `json:"v" items.readOnly:"true"`
}
type T264_readOnly_MInt_ struct {
	V map[string]int `json:"v" readOnly:"true"`
}
type T265_readOnly_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.readOnly:"true"`
}
type T266_readOnly_PStr_ struct {
	V *string `json:"v" readOnly:"true"`
}
type T267_readOnly_NStr_ struct {
	V NamedS `json:"v" readOnly:"true"`
}
type T268_readOnly_NList_ struct {
	V NamedL `json:"v" readOnly:"true"`
}
type T269_readOnly_NList_items struct {
	V NamedL `json:"v" items.readOnly:"true"`
}
type T270_readOnly_Tm_ struct {
	V time.Time `json:"v" readOnly:"true"`
}
type T271_writeOnly_Str_ struct {
	V string `json:"v" writeOnly:"true"`
}
type T272_writeOnly_Int_ struct {
	V int `json:"v" writeOnly:"true"`
}
type T273_writeOnly_Flt_ struct {
	V float64 `json:"v" writeOnly:"true"`
}
type T274_writeOnly_Bool_ struct {
	V bool `json:"v" writeOnly:"true"`
}
type T275_writeOnly_SStr_ struct {
	V []string `json:"v" writeOnly:"true"`
}
type T276_writeOnly_SStr_items struct {
	V []string `json:"v" items.writeOnly:"true"`
}
type T277_writeOnly_SInt_ struct {
	V []int `json:"v" writeOnly:"true"`
}
type T278_writeOnly_SInt_items struct {
	V []int `json:"v" items.writeOnly:"true"`
}
type T279_writeOnly_MInt_ struct {
	V map[string]int `json:"v" writeOnly:"true"`
}
type T280_writeOnly_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.writeOnly:"true"`
}
type T281_writeOnly_PStr_ struct {
	V *string `json:"v" writeOnly:"true"`
}
type T282_writeOnly_NStr_ struct {
	V NamedS `json:"v" writeOnly:"true"`
}
type T283_writeOnly_NList_ struct {
	V NamedL `json:"v" writeOnly:"true"`
}
type T284_writeOnly_NList_items struct {
	V NamedL `json:"v" items.writeOnly:"true"`
}
type T285_writeOnly_Tm_ struct {
	V time.Time `json:"v" writeOnly:"true"`
}
type T286_deprecated_Str_ struct {
	V string `json:"v" deprecated:"true"`
}
type T287_deprecated_Int_ struct {
	V int `json:"v" deprecated:"true"`
}
type T288_deprecated_Flt_ struct {
	V float64 `json:"v" deprecated:"true"`
}
type T289_deprecated_Bool_ struct {
	V bool `json:"v" deprecated:"true"`
}
type T290_deprecated_SStr_ struct {
	V []string `json:"v" deprecated:"true"`
}
type T291_deprecated_SStr_items struct {
	V []string `json:"v" items.deprecated:"true"`
}
type T292_deprecated_SInt_ struct {
	V []int `json:"v" deprecated:"true"`
}
type T293_deprecated_SInt_items struct {
	V []int `json:"v" items.deprecated:"true"`
}
type T294_deprecated_MInt_ struct {
	V map[string]int `json:"v" deprecated:"true"`
}
type T295_deprecated_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.deprecated:"true"`
}
type T296_deprecated_PStr_ struct {
	V *string `json:"v" deprecated:"true"`
}
type T297_deprecated_NStr_ struct {
	V NamedS `json:"v" deprecated:"true"`
}
type T298_deprecated_NList_ struct {
	V NamedL `json:"v" deprecated:"true"`
}
type T299_deprecated_NList_items struct {
	V NamedL `json:"v" items.deprecated:"true"`
}
type T300_deprecated_Tm_ struct {
	V time.Time `json:"v" deprecated:"true"`
}
type T301_minItems_Str_ struct {
	V string `json:"v" minItems:"1"`
}
type T302_minItems_Int_ struct {
	V int `json:"v" minItems:"1"`
}
type T303_minItems_Flt_ struct {
	V float64 `json:"v" minItems:"1"`
}
type T304_minItems_Bool_ struct {
	V bool `json:"v" minItems:"1"`
}
type T305_minItems_SStr_ struct {
	V []string `json:"v" minItems:"1"`
}
type T306_minItems_SStr_items struct {
	V []string `json:"v" items.minItems:"1"`
}
type T307_minItems_SInt_ struct {
	V []int `json:"v" minItems:"1"`
}
type T308_minItems_SInt_items struct {
	V []int `json:"v" items.minItems:"1"`
}
type T309_minItems_MInt_ struct {
	V map[string]int `json:"v" minItems:"1"`
}
type T310_minItems_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.minItems:"1"`
}
type T311_minItems_PStr_ struct {
	V *string `json:"v" minItems:"1"`
}
type T312_minItems_NStr_ struct {
	V NamedS `json:"v" minItems:"1"`
}
type T313_minItems_NList_ struct {
	V NamedL `json:"v" minItems:"1"`
}
type T314_minItems_NList_items struct {
	V NamedL `json:"v" items.minItems:"1"`
}
type T315_minItems_Tm_ struct {
	V time.Time `json:"v" minItems:"1"`
}
type T316_maxItems_Str_ struct {
	V string `json:"v" maxItems:"9"`
}
type T317_maxItems_Int_ struct {
	V int `json:"v" maxItems:"9"`
}
type T318_maxItems_Flt_ struct {
	V float64 `json:"v" maxItems:"9"`
}
type T319_maxItems_Bool_ struct {
	V bool `json:"v" maxItems:"9"`
}
type T320_maxItems_SStr_ struct {
	V []string `json:"v" maxItems:"9"`
}
type T321_maxItems_SStr_items struct {
	V []string `json:"v" items.maxItems:"9"`
}
type T322_maxItems_SInt_ struct {
	V []int `json:"v" maxItems:"9"`
}
type T323_maxItems_SInt_items struct {
	V []int `json:"v" items.maxItems:"9"`
}
type T324_maxItems_MInt_ struct {
	V map[string]int `json:"v" maxItems:"9"`
}
type T325_maxItems_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.maxItems:"9"`
}
type T326_maxItems_PStr_ struct {
	V *string `json:"v" maxItems:"9"`
}
type T327_maxItems_NStr_ struct {
	V NamedS `json:"v" maxItems:"9"`
}
type T328_maxItems_NList_ struct {
	V NamedL `json:"v" maxItems:"9"`
}
type T329_maxItems_NList_items struct {
	V NamedL `json:"v" items.maxItems:"9"`
}
type T330_maxItems_Tm_ struct {
	V time.Time `json:"v" maxItems:"9"`
}
type T331_uniqueItems_Str_ struct {
	V string `json:"v" uniqueItems:"true"`
}
type T332_uniqueItems_Int_ struct {
	V int `json:"v" uniqueItems:"true"`
}
type T333_uniqueItems_Flt_ struct {
	V float64 `json:"v" uniqueItems:"true"`
}
type T334_uniqueItems_Bool_ struct {
	V bool `json:"v" uniqueItems:"true"`
}
type T335_uniqueItems_SStr_ struct {
	V []string `json:"v" uniqueItems:"true"`
}
type T336_uniqueItems_SStr_items struct {
	V []string `json:"v" items.uniqueItems:"true"`
}
type T337_uniqueItems_SInt_ struct {
	V []int `json:"v" uniqueItems:"true"`
}
type T338_uniqueItems_SInt_items struct {
	V []int `json:"v" items.uniqueItems:"true"`
}
type T339_uniqueItems_MInt_ struct {
	V map[string]int `json:"v" uniqueItems:"true"`
}
type T340_uniqueItems_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.uniqueItems:"true"`
}
type T341_uniqueItems_PStr_ struct {
	V *string `json:"v" uniqueItems:"true"`
}
type T342_uniqueItems_NStr_ struct {
	V NamedS `json:"v" uniqueItems:"true"`
}
type T343_uniqueItems_NList_ struct {
	V NamedL `json:"v" uniqueItems:"true"`
}
type T344_uniqueItems_NList_items struct {
	V NamedL `json:"v" items.uniqueItems:"true"`
}
type T345_uniqueItems_Tm_ struct {
	V time.Time `json:"v" uniqueItems:"true"`
}
type T346_minProperties_Str_ struct {
	V string `json:"v" minProperties:"1"`
}
type T347_minProperties_Int_ struct {
	V int `json:"v" minProperties:"1"`
}
type T348_minProperties_Flt_ struct {
	V float64 `json:"v" minProperties:"1"`
}
type T349_minProperties_Bool_ struct {
	V bool `json:"v" minProperties:"1"`
}
type T350_minProperties_SStr_ struct {
	V []string `json:"v" minProperties:"1"`
}
type T351_minProperties_SStr_items struct {
	V []string `json:"v" items.minProperties:"1"`
}
type T352_minProperties_SInt_ struct {
	V []int `json:"v" minProperties:"1"`
}
type T353_minProperties_SInt_items struct {
	V []int `json:"v" items.minProperties:"1"`
}
type T354_minProperties_MInt_ struct {
	V map[string]int `json:"v" minProperties:"1"`
}
type T355_minProperties_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.minProperties:"1"`
}
type T356_minProperties_PStr_ struct {
	V *string `json:"v" minProperties:"1"`
}
type T357_minProperties_NStr_ struct {
	V NamedS `json:"v" minProperties:"1"`
}
type T358_minProperties_NList_ struct {
	V NamedL `json:"v" minProperties:"1"`
}
type T359_minProperties_NList_items struct {
	V NamedL `json:"v" items.minProperties:"1"`
}
type T360_minProperties_Tm_ struct {
	V time.Time `json:"v" minProperties:"1"`
}
type T361_maxProperties_Str_ struct {
	V string `json:"v" maxProperties:"9"`
}
type T362_maxProperties_Int_ struct {
	V int `json:"v" maxProperties:"9"`
}
type T363_maxProperties_Flt_ struct {
	V float64 `json:"v" maxProperties:"9"`
}
type T364_maxProperties_Bool_ struct {
	V bool `json:"v" maxProperties:"9"`
}
type T365_maxProperties_SStr_ struct {
	V []string `json:"v" maxProperties:"9"`
}
type T366_maxProperties_SStr_items struct {
	V []string `json:"v" items.maxProperties:"9"`
}
type T367_maxProperties_SInt_ struct {
	V []int `json:"v" maxProperties:"9"`
}
type T368_maxProperties_SInt_items struct {
	V []int `json:"v" items.maxProperties:"9"`
}
type T369_maxProperties_MInt_ struct {
	V map[string]int `json:"v" maxProperties:"9"`
}
type T370_maxProperties_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.maxProperties:"9"`
}
type T371_maxProperties_PStr_ struct {
	V *string `json:"v" maxProperties:"9"`
}
type T372_maxProperties_NStr_ struct {
	V NamedS `json:"v" maxProperties:"9"`
}
type T373_maxProperties_NList_ struct {
	V NamedL `json:"v" maxProperties:"9"`
}
type T374_maxProperties_NList_items struct {
	V NamedL `json:"v" items.maxProperties:"9"`
}
type T375_maxProperties_Tm_ struct {
	V time.Time `json:"v" maxProperties:"9"`
}
type T376_contentEncoding_Str_ struct {
	V string `json:"v" contentEncoding:"base64"`
}
type T377_contentEncoding_Int_ struct {
	V int `json:"v" contentEncoding:"base64"`
}
type T378_contentEncoding_Flt_ struct {
	V float64 `json:"v" contentEncoding:"base64"`
}
type T379_contentEncoding_Bool_ struct {
	V bool `json:"v" contentEncoding:"base64"`
}
type T380_contentEncoding_SStr_ struct {
	V []string `json:"v" contentEncoding:"base64"`
}
type T381_contentEncoding_SStr_items struct {
	V []string `json:"v" items.contentEncoding:"base64"`
}
type T382_contentEncoding_SInt_ struct {
	V []int `json:"v" contentEncoding:"base64"`
}
type T383_contentEncoding_SInt_items struct {
	V []int `json:"v" items.contentEncoding:"base64"`
}
type T384_contentEncoding_MInt_ struct {
	V map[string]int `json:"v" contentEncoding:"base64"`
}
type T385_contentEncoding_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.contentEncoding:"base64"`
}
type T386_contentEncoding_PStr_ struct {
	V *string `json:"v" contentEncoding:"base64"`
}
type T387_contentEncoding_NStr_ struct {
	V NamedS `json:"v" contentEncoding:"base64"`
}
type T388_contentEncoding_NList_ struct {
	V NamedL `json:"v" contentEncoding:"base64"`
}
type T389_contentEncoding_NList_items struct {
	V NamedL `json:"v" items.contentEncoding:"base64"`
}
type T390_contentEncoding_Tm_ struct {
	V time.Time `json:"v" contentEncoding:"base64"`
}
type T391_contentMediaType_Str_ struct {
	V string `json:"v" contentMediaType:"text/plain"`
}
type T392_contentMediaType_Int_ struct {
	V int `json:"v" contentMediaType:"text/plain"`
}
type T393_contentMediaType_Flt_ struct {
	V float64 `json:"v" contentMediaType:"text/plain"`
}
type T394_contentMediaType_Bool_ struct {
	V bool `json:"v" contentMediaType:"text/plain"`
}
type T395_contentMediaType_SStr_ struct {
	V []string `json:"v" contentMediaType:"text/plain"`
}
type T396_contentMediaType_SStr_items struct {
	V []string `json:"v" items.contentMediaType:"text/plain"`
}
type T397_contentMediaType_SInt_ struct {
	V []int `json:"v" contentMediaType:"text/plain"`
}
type T398_contentMediaType_SInt_items struct {
	V []int `json:"v" items.contentMediaType:"text/plain"`
}
type T399_contentMediaType_MInt_ struct {
	V map[string]int `json:"v" contentMediaType:"text/plain"`
}
type T400_contentMediaType_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.contentMediaType:"text/plain"`
}
type T401_contentMediaType_PStr_ struct {
	V *string `json:"v" contentMediaType:"text/plain"`
}
type T402_contentMediaType_NStr_ struct {
	V NamedS `json:"v" contentMediaType:"text/plain"`
}
type T403_contentMediaType_NList_ struct {
	V NamedL `json:"v" contentMediaType:"text/plain"`
}
type T404_contentMediaType_NList_items struct {
	V NamedL `json:"v" items.contentMediaType:"text/plain"`
}
type T405_contentMediaType_Tm_ struct {
	V time.Time `json:"v" contentMediaType:"text/plain"`
}
type T406_nullable_Str_ struct {
	V string `json:"v" nullable:"true"`
}
type T407_nullable_Int_ struct {
	V int `json:"v" nullable:"true"`
}
type T408_nullable_Flt_ struct {
	V float64 `json:"v" nullable:"true"`
}
type T409_nullable_Bool_ struct {
	V bool `json:"v" nullable:"true"`
}
type T410_nullable_SStr_ struct {
	V []string `json:"v" nullable:"true"`
}
type T411_nullable_SStr_items struct {
	V []string `json:"v" items.nullable:"true"`
}
type T412_nullable_SInt_ struct {
	V []int `json:"v" nullable:"true"`
}
type T413_nullable_SInt_items struct {
	V []int `json:"v" items.nullable:"true"`
}
type T414_nullable_MInt_ struct {
	V map[string]int `json:"v" nullable:"true"`
}
type T415_nullable_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.nullable:"true"`
}
type T416_nullable_PStr_ struct {
	V *string `json:"v" nullable:"true"`
}
type T417_nullable_NStr_ struct {
	V NamedS `json:"v" nullable:"true"`
}
type T418_nullable_NList_ struct {
	V NamedL `json:"v" nullable:"true"`
}
type T419_nullable_NList_items struct {
	V NamedL `json:"v" items.nullable:"true"`
}
type T420_nullable_Tm_ struct {
	V time.Time `json:"v" nullable:"true"`
}
type T421_required_Str_ struct {
	V string `json:"v" required:"true"`
}
type T422_required_Int_ struct {
	V int `json:"v" required:"true"`
}
type T423_required_Flt_ struct {
	V float64 `json:"v" required:"true"`
}
type T424_required_Bool_ struct {
	V bool `json:"v" required:"true"`
}
type T425_required_SStr_ struct {
	V []string `json:"v" required:"true"`
}
type T426_required_SStr_items struct {
	V []string `json:"v" items.required:"true"`
}
type T427_required_SInt_ struct {
	V []int `json:"v" required:"true"`
}
type T428_required_SInt_items struct {
	V []int `json:"v" items.required:"true"`
}
type T429_required_MInt_ struct {
	V map[string]int `json:"v" required:"true"`
}
type T430_required_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.required:"true"`
}
type T431_required_PStr_ struct {
	V *string `json:"v" required:"true"`
}
type T432_required_NStr_ struct {
	V NamedS `json:"v" required:"true"`
}
type T433_required_NList_ struct {
	V NamedL `json:"v" required:"true"`
}
type T434_required_NList_items struct {
	V NamedL `json:"v" items.required:"true"`
}
type T435_required_Tm_ struct {
	V time.Time `json:"v" required:"true"`
}
type T436_xext_Str_ struct {
	V string `json:"v" x-ext:"v"`
}
type T437_xext_Int_ struct {
	V int `json:"v" x-ext:"v"`
}
type T438_xext_Flt_ struct {
	V float64 `json:"v" x-ext:"v"`
}
type T439_xext_Bool_ struct {
	V bool `json:"v" x-ext:"v"`
}
type T440_xext_SStr_ struct {
	V []string `json:"v" x-ext:"v"`
}
type T441_xext_SStr_items struct {
	V []string `json:"v" items.x-ext:"v"`
}
type T442_xext_SInt_ struct {
	V []int `json:"v" x-ext:"v"`
}
type T443_xext_SInt_items struct {
	V []int `json:"v" items.x-ext:"v"`
}
type T444_xext_MInt_ struct {
	V map[string]int `json:"v" x-ext:"v"`
}
type T445_xext_MInt_additionalProperties struct {
	V map[string]int `json:"v" additionalProperties.x-ext:"v"`
}
type T446_xext_PStr_ struct {
	V *string `json:"v" x-ext:"v"`
}
type T447_xext_NStr_ struct {
	V NamedS `json:"v" x-ext:"v"`
}
type T448_xext_NList_ struct {
	V NamedL `json:"v" x-ext:"v"`
}
type T449_xext_NList_items struct {
	V NamedL `json:"v" items.x-ext:"v"`
}
type T450_xext_Tm_ struct {
	V time.Time `json:"v" x-ext:"v"`
}
type T451_enum_Null_ struct {
	V NullOnly `json:"v" enum:"[null]"`
}
type T452_enum_SNull_items struct {
	V []NullOnly `json:"v" items.enum:"[null]"`
}
type T453_enum_MNull_additionalProperties struct {
	V map[string]NullOnly `json:"v" additionalProperties.enum:"[null]"`
}
type T454_const_Null_ struct {
	V NullOnly `json:"v" const:"null"`
}
type T455_const_SNull_items struct {
	V []NullOnly `json:"v" items.const:"null"`
}
type T456_const_MNull_additionalProperties struct {
	V map[string]NullOnly `json:"v" additionalProperties.const:"null"`
}
type T457_default_Null_ struct {
	V NullOnly `json:"v" default:"null"`
}
type T458_default_SNull_items struct {
	V []NullOnly `json:"v" items.default:"null"`
}
type T459_default_MNull_additionalProperties struct {
	V map[string]NullOnly `json:"v" additionalProperties.default:"null"`
}
type T460_example_Null_ struct {
	V NullOnly `json:"v" example:"null"`
}
type T461_example_SNull_items struct {
	V []NullOnly `json:"v" items.example:"null"`
}
type T462_example_MNull_additionalProperties struct {
	V map[string]NullOnly `json:"v" additionalProperties.example:"null"`
}
type T463_examples_Null_ struct {
	V NullOnly `json:"v" examples:"[null]"`
}
type T464_examples_SNull_items struct {
	V []NullOnly `json:"v" items.examples:"[null]"`
}
type T465_examples_MNull_additionalProperties struct {
	V map[string]NullOnly `json:"v" additionalProperties.examples:"[null]"`
}
type T466_enum_SInt_array struct {
	V []int `json:"v" enum:"[1,2]"`
}
type T467_enum_MInt_array struct {
	V map[string]int `json:"v" enum:"[1,2]"`
}
type T468_maximum_SPPEnum_items struct {
	V []**EnumInt `json:"v" items.maximum:"9"`
}
type T469_maximum_MPPEnum_additionalProperties struct {
	V map[string]**EnumInt `json:"v" additionalProperties.maximum:"9"`
}
type T470_maxLength_Null_ struct {
	V NullOnly `json:"v" maxLength:"3"`
}
type T471_minimum_Null_ struct {
	V NullOnly `json:"v" minimum:"3"`
}
type T472_maxLength_Null_items struct {
	V NullOnly `json:"v" items.maxLength:"3"`
}
type T473_default_Null_additionalProperties struct {
	V NullOnly `json:"v" additionalProperties.default:"x"`
}
type T474_minimum_SNull_items struct {
	V []NullOnly `json:"v" items.minimum:"1"`
}
type T475_maximum_MNull_additionalProperties struct {
	V map[string]NullOnly `json:"v" additionalProperties.maximum:"1"`
}
type T476_enum_Null_bare struct {
	V NullOnly `json:"v" enum:"null"`
}

// TagCase is one tag-matrix case: a struct whose field carries the tag under test.
type TagCase struct {
	Name string
	T    reflect.Type
}

// Marshalers lists the types the reflector's marshaler check reports for the
// case, acknowledged so that its schema is reflected.
func (c TagCase) Marshalers() []reflect.Type { return tagMarshalers[c.Name] }

// TagMatrix lists the tag cases: the numbered ones first, then the additions
// sorted by name.
var TagMatrix = slices.Concat(numberedTagCases, sortedTagCases(addedTagCases))

var numberedTagCases = []TagCase{
	{"T1_minimum_Str_", reflect.TypeFor[T1_minimum_Str_]()},
	{"T2_minimum_Int_", reflect.TypeFor[T2_minimum_Int_]()},
	{"T3_minimum_Flt_", reflect.TypeFor[T3_minimum_Flt_]()},
	{"T4_minimum_Bool_", reflect.TypeFor[T4_minimum_Bool_]()},
	{"T5_minimum_SStr_", reflect.TypeFor[T5_minimum_SStr_]()},
	{"T6_minimum_SStr_items", reflect.TypeFor[T6_minimum_SStr_items]()},
	{"T7_minimum_SInt_", reflect.TypeFor[T7_minimum_SInt_]()},
	{"T8_minimum_SInt_items", reflect.TypeFor[T8_minimum_SInt_items]()},
	{"T9_minimum_MInt_", reflect.TypeFor[T9_minimum_MInt_]()},
	{"T10_minimum_MInt_additionalProperties", reflect.TypeFor[T10_minimum_MInt_additionalProperties]()},
	{"T11_minimum_PStr_", reflect.TypeFor[T11_minimum_PStr_]()},
	{"T12_minimum_NStr_", reflect.TypeFor[T12_minimum_NStr_]()},
	{"T13_minimum_NList_", reflect.TypeFor[T13_minimum_NList_]()},
	{"T14_minimum_NList_items", reflect.TypeFor[T14_minimum_NList_items]()},
	{"T15_minimum_Tm_", reflect.TypeFor[T15_minimum_Tm_]()},
	{"T16_maximum_Str_", reflect.TypeFor[T16_maximum_Str_]()},
	{"T17_maximum_Int_", reflect.TypeFor[T17_maximum_Int_]()},
	{"T18_maximum_Flt_", reflect.TypeFor[T18_maximum_Flt_]()},
	{"T19_maximum_Bool_", reflect.TypeFor[T19_maximum_Bool_]()},
	{"T20_maximum_SStr_", reflect.TypeFor[T20_maximum_SStr_]()},
	{"T21_maximum_SStr_items", reflect.TypeFor[T21_maximum_SStr_items]()},
	{"T22_maximum_SInt_", reflect.TypeFor[T22_maximum_SInt_]()},
	{"T23_maximum_SInt_items", reflect.TypeFor[T23_maximum_SInt_items]()},
	{"T24_maximum_MInt_", reflect.TypeFor[T24_maximum_MInt_]()},
	{"T25_maximum_MInt_additionalProperties", reflect.TypeFor[T25_maximum_MInt_additionalProperties]()},
	{"T26_maximum_PStr_", reflect.TypeFor[T26_maximum_PStr_]()},
	{"T27_maximum_NStr_", reflect.TypeFor[T27_maximum_NStr_]()},
	{"T28_maximum_NList_", reflect.TypeFor[T28_maximum_NList_]()},
	{"T29_maximum_NList_items", reflect.TypeFor[T29_maximum_NList_items]()},
	{"T30_maximum_Tm_", reflect.TypeFor[T30_maximum_Tm_]()},
	{"T31_exclusiveMinimum_Str_", reflect.TypeFor[T31_exclusiveMinimum_Str_]()},
	{"T32_exclusiveMinimum_Int_", reflect.TypeFor[T32_exclusiveMinimum_Int_]()},
	{"T33_exclusiveMinimum_Flt_", reflect.TypeFor[T33_exclusiveMinimum_Flt_]()},
	{"T34_exclusiveMinimum_Bool_", reflect.TypeFor[T34_exclusiveMinimum_Bool_]()},
	{"T35_exclusiveMinimum_SStr_", reflect.TypeFor[T35_exclusiveMinimum_SStr_]()},
	{"T36_exclusiveMinimum_SStr_items", reflect.TypeFor[T36_exclusiveMinimum_SStr_items]()},
	{"T37_exclusiveMinimum_SInt_", reflect.TypeFor[T37_exclusiveMinimum_SInt_]()},
	{"T38_exclusiveMinimum_SInt_items", reflect.TypeFor[T38_exclusiveMinimum_SInt_items]()},
	{"T39_exclusiveMinimum_MInt_", reflect.TypeFor[T39_exclusiveMinimum_MInt_]()},
	{"T40_exclusiveMinimum_MInt_additionalProperties", reflect.TypeFor[T40_exclusiveMinimum_MInt_additionalProperties]()},
	{"T41_exclusiveMinimum_PStr_", reflect.TypeFor[T41_exclusiveMinimum_PStr_]()},
	{"T42_exclusiveMinimum_NStr_", reflect.TypeFor[T42_exclusiveMinimum_NStr_]()},
	{"T43_exclusiveMinimum_NList_", reflect.TypeFor[T43_exclusiveMinimum_NList_]()},
	{"T44_exclusiveMinimum_NList_items", reflect.TypeFor[T44_exclusiveMinimum_NList_items]()},
	{"T45_exclusiveMinimum_Tm_", reflect.TypeFor[T45_exclusiveMinimum_Tm_]()},
	{"T46_exclusiveMaximum_Str_", reflect.TypeFor[T46_exclusiveMaximum_Str_]()},
	{"T47_exclusiveMaximum_Int_", reflect.TypeFor[T47_exclusiveMaximum_Int_]()},
	{"T48_exclusiveMaximum_Flt_", reflect.TypeFor[T48_exclusiveMaximum_Flt_]()},
	{"T49_exclusiveMaximum_Bool_", reflect.TypeFor[T49_exclusiveMaximum_Bool_]()},
	{"T50_exclusiveMaximum_SStr_", reflect.TypeFor[T50_exclusiveMaximum_SStr_]()},
	{"T51_exclusiveMaximum_SStr_items", reflect.TypeFor[T51_exclusiveMaximum_SStr_items]()},
	{"T52_exclusiveMaximum_SInt_", reflect.TypeFor[T52_exclusiveMaximum_SInt_]()},
	{"T53_exclusiveMaximum_SInt_items", reflect.TypeFor[T53_exclusiveMaximum_SInt_items]()},
	{"T54_exclusiveMaximum_MInt_", reflect.TypeFor[T54_exclusiveMaximum_MInt_]()},
	{"T55_exclusiveMaximum_MInt_additionalProperties", reflect.TypeFor[T55_exclusiveMaximum_MInt_additionalProperties]()},
	{"T56_exclusiveMaximum_PStr_", reflect.TypeFor[T56_exclusiveMaximum_PStr_]()},
	{"T57_exclusiveMaximum_NStr_", reflect.TypeFor[T57_exclusiveMaximum_NStr_]()},
	{"T58_exclusiveMaximum_NList_", reflect.TypeFor[T58_exclusiveMaximum_NList_]()},
	{"T59_exclusiveMaximum_NList_items", reflect.TypeFor[T59_exclusiveMaximum_NList_items]()},
	{"T60_exclusiveMaximum_Tm_", reflect.TypeFor[T60_exclusiveMaximum_Tm_]()},
	{"T61_multipleOf_Str_", reflect.TypeFor[T61_multipleOf_Str_]()},
	{"T62_multipleOf_Int_", reflect.TypeFor[T62_multipleOf_Int_]()},
	{"T63_multipleOf_Flt_", reflect.TypeFor[T63_multipleOf_Flt_]()},
	{"T64_multipleOf_Bool_", reflect.TypeFor[T64_multipleOf_Bool_]()},
	{"T65_multipleOf_SStr_", reflect.TypeFor[T65_multipleOf_SStr_]()},
	{"T66_multipleOf_SStr_items", reflect.TypeFor[T66_multipleOf_SStr_items]()},
	{"T67_multipleOf_SInt_", reflect.TypeFor[T67_multipleOf_SInt_]()},
	{"T68_multipleOf_SInt_items", reflect.TypeFor[T68_multipleOf_SInt_items]()},
	{"T69_multipleOf_MInt_", reflect.TypeFor[T69_multipleOf_MInt_]()},
	{"T70_multipleOf_MInt_additionalProperties", reflect.TypeFor[T70_multipleOf_MInt_additionalProperties]()},
	{"T71_multipleOf_PStr_", reflect.TypeFor[T71_multipleOf_PStr_]()},
	{"T72_multipleOf_NStr_", reflect.TypeFor[T72_multipleOf_NStr_]()},
	{"T73_multipleOf_NList_", reflect.TypeFor[T73_multipleOf_NList_]()},
	{"T74_multipleOf_NList_items", reflect.TypeFor[T74_multipleOf_NList_items]()},
	{"T75_multipleOf_Tm_", reflect.TypeFor[T75_multipleOf_Tm_]()},
	{"T76_minLength_Str_", reflect.TypeFor[T76_minLength_Str_]()},
	{"T77_minLength_Int_", reflect.TypeFor[T77_minLength_Int_]()},
	{"T78_minLength_Flt_", reflect.TypeFor[T78_minLength_Flt_]()},
	{"T79_minLength_Bool_", reflect.TypeFor[T79_minLength_Bool_]()},
	{"T80_minLength_SStr_", reflect.TypeFor[T80_minLength_SStr_]()},
	{"T81_minLength_SStr_items", reflect.TypeFor[T81_minLength_SStr_items]()},
	{"T82_minLength_SInt_", reflect.TypeFor[T82_minLength_SInt_]()},
	{"T83_minLength_SInt_items", reflect.TypeFor[T83_minLength_SInt_items]()},
	{"T84_minLength_MInt_", reflect.TypeFor[T84_minLength_MInt_]()},
	{"T85_minLength_MInt_additionalProperties", reflect.TypeFor[T85_minLength_MInt_additionalProperties]()},
	{"T86_minLength_PStr_", reflect.TypeFor[T86_minLength_PStr_]()},
	{"T87_minLength_NStr_", reflect.TypeFor[T87_minLength_NStr_]()},
	{"T88_minLength_NList_", reflect.TypeFor[T88_minLength_NList_]()},
	{"T89_minLength_NList_items", reflect.TypeFor[T89_minLength_NList_items]()},
	{"T90_minLength_Tm_", reflect.TypeFor[T90_minLength_Tm_]()},
	{"T91_maxLength_Str_", reflect.TypeFor[T91_maxLength_Str_]()},
	{"T92_maxLength_Int_", reflect.TypeFor[T92_maxLength_Int_]()},
	{"T93_maxLength_Flt_", reflect.TypeFor[T93_maxLength_Flt_]()},
	{"T94_maxLength_Bool_", reflect.TypeFor[T94_maxLength_Bool_]()},
	{"T95_maxLength_SStr_", reflect.TypeFor[T95_maxLength_SStr_]()},
	{"T96_maxLength_SStr_items", reflect.TypeFor[T96_maxLength_SStr_items]()},
	{"T97_maxLength_SInt_", reflect.TypeFor[T97_maxLength_SInt_]()},
	{"T98_maxLength_SInt_items", reflect.TypeFor[T98_maxLength_SInt_items]()},
	{"T99_maxLength_MInt_", reflect.TypeFor[T99_maxLength_MInt_]()},
	{"T100_maxLength_MInt_additionalProperties", reflect.TypeFor[T100_maxLength_MInt_additionalProperties]()},
	{"T101_maxLength_PStr_", reflect.TypeFor[T101_maxLength_PStr_]()},
	{"T102_maxLength_NStr_", reflect.TypeFor[T102_maxLength_NStr_]()},
	{"T103_maxLength_NList_", reflect.TypeFor[T103_maxLength_NList_]()},
	{"T104_maxLength_NList_items", reflect.TypeFor[T104_maxLength_NList_items]()},
	{"T105_maxLength_Tm_", reflect.TypeFor[T105_maxLength_Tm_]()},
	{"T106_pattern_Str_", reflect.TypeFor[T106_pattern_Str_]()},
	{"T107_pattern_Int_", reflect.TypeFor[T107_pattern_Int_]()},
	{"T108_pattern_Flt_", reflect.TypeFor[T108_pattern_Flt_]()},
	{"T109_pattern_Bool_", reflect.TypeFor[T109_pattern_Bool_]()},
	{"T110_pattern_SStr_", reflect.TypeFor[T110_pattern_SStr_]()},
	{"T111_pattern_SStr_items", reflect.TypeFor[T111_pattern_SStr_items]()},
	{"T112_pattern_SInt_", reflect.TypeFor[T112_pattern_SInt_]()},
	{"T113_pattern_SInt_items", reflect.TypeFor[T113_pattern_SInt_items]()},
	{"T114_pattern_MInt_", reflect.TypeFor[T114_pattern_MInt_]()},
	{"T115_pattern_MInt_additionalProperties", reflect.TypeFor[T115_pattern_MInt_additionalProperties]()},
	{"T116_pattern_PStr_", reflect.TypeFor[T116_pattern_PStr_]()},
	{"T117_pattern_NStr_", reflect.TypeFor[T117_pattern_NStr_]()},
	{"T118_pattern_NList_", reflect.TypeFor[T118_pattern_NList_]()},
	{"T119_pattern_NList_items", reflect.TypeFor[T119_pattern_NList_items]()},
	{"T120_pattern_Tm_", reflect.TypeFor[T120_pattern_Tm_]()},
	{"T121_format_Str_", reflect.TypeFor[T121_format_Str_]()},
	{"T122_format_Int_", reflect.TypeFor[T122_format_Int_]()},
	{"T123_format_Flt_", reflect.TypeFor[T123_format_Flt_]()},
	{"T124_format_Bool_", reflect.TypeFor[T124_format_Bool_]()},
	{"T125_format_SStr_", reflect.TypeFor[T125_format_SStr_]()},
	{"T126_format_SStr_items", reflect.TypeFor[T126_format_SStr_items]()},
	{"T127_format_SInt_", reflect.TypeFor[T127_format_SInt_]()},
	{"T128_format_SInt_items", reflect.TypeFor[T128_format_SInt_items]()},
	{"T129_format_MInt_", reflect.TypeFor[T129_format_MInt_]()},
	{"T130_format_MInt_additionalProperties", reflect.TypeFor[T130_format_MInt_additionalProperties]()},
	{"T131_format_PStr_", reflect.TypeFor[T131_format_PStr_]()},
	{"T132_format_NStr_", reflect.TypeFor[T132_format_NStr_]()},
	{"T133_format_NList_", reflect.TypeFor[T133_format_NList_]()},
	{"T134_format_NList_items", reflect.TypeFor[T134_format_NList_items]()},
	{"T135_format_Tm_", reflect.TypeFor[T135_format_Tm_]()},
	{"T136_title_Str_", reflect.TypeFor[T136_title_Str_]()},
	{"T137_title_Int_", reflect.TypeFor[T137_title_Int_]()},
	{"T138_title_Flt_", reflect.TypeFor[T138_title_Flt_]()},
	{"T139_title_Bool_", reflect.TypeFor[T139_title_Bool_]()},
	{"T140_title_SStr_", reflect.TypeFor[T140_title_SStr_]()},
	{"T141_title_SStr_items", reflect.TypeFor[T141_title_SStr_items]()},
	{"T142_title_SInt_", reflect.TypeFor[T142_title_SInt_]()},
	{"T143_title_SInt_items", reflect.TypeFor[T143_title_SInt_items]()},
	{"T144_title_MInt_", reflect.TypeFor[T144_title_MInt_]()},
	{"T145_title_MInt_additionalProperties", reflect.TypeFor[T145_title_MInt_additionalProperties]()},
	{"T146_title_PStr_", reflect.TypeFor[T146_title_PStr_]()},
	{"T147_title_NStr_", reflect.TypeFor[T147_title_NStr_]()},
	{"T148_title_NList_", reflect.TypeFor[T148_title_NList_]()},
	{"T149_title_NList_items", reflect.TypeFor[T149_title_NList_items]()},
	{"T150_title_Tm_", reflect.TypeFor[T150_title_Tm_]()},
	{"T151_description_Str_", reflect.TypeFor[T151_description_Str_]()},
	{"T152_description_Int_", reflect.TypeFor[T152_description_Int_]()},
	{"T153_description_Flt_", reflect.TypeFor[T153_description_Flt_]()},
	{"T154_description_Bool_", reflect.TypeFor[T154_description_Bool_]()},
	{"T155_description_SStr_", reflect.TypeFor[T155_description_SStr_]()},
	{"T156_description_SStr_items", reflect.TypeFor[T156_description_SStr_items]()},
	{"T157_description_SInt_", reflect.TypeFor[T157_description_SInt_]()},
	{"T158_description_SInt_items", reflect.TypeFor[T158_description_SInt_items]()},
	{"T159_description_MInt_", reflect.TypeFor[T159_description_MInt_]()},
	{"T160_description_MInt_additionalProperties", reflect.TypeFor[T160_description_MInt_additionalProperties]()},
	{"T161_description_PStr_", reflect.TypeFor[T161_description_PStr_]()},
	{"T162_description_NStr_", reflect.TypeFor[T162_description_NStr_]()},
	{"T163_description_NList_", reflect.TypeFor[T163_description_NList_]()},
	{"T164_description_NList_items", reflect.TypeFor[T164_description_NList_items]()},
	{"T165_description_Tm_", reflect.TypeFor[T165_description_Tm_]()},
	{"T166_doc_Str_", reflect.TypeFor[T166_doc_Str_]()},
	{"T167_doc_Int_", reflect.TypeFor[T167_doc_Int_]()},
	{"T168_doc_Flt_", reflect.TypeFor[T168_doc_Flt_]()},
	{"T169_doc_Bool_", reflect.TypeFor[T169_doc_Bool_]()},
	{"T170_doc_SStr_", reflect.TypeFor[T170_doc_SStr_]()},
	{"T171_doc_SStr_items", reflect.TypeFor[T171_doc_SStr_items]()},
	{"T172_doc_SInt_", reflect.TypeFor[T172_doc_SInt_]()},
	{"T173_doc_SInt_items", reflect.TypeFor[T173_doc_SInt_items]()},
	{"T174_doc_MInt_", reflect.TypeFor[T174_doc_MInt_]()},
	{"T175_doc_MInt_additionalProperties", reflect.TypeFor[T175_doc_MInt_additionalProperties]()},
	{"T176_doc_PStr_", reflect.TypeFor[T176_doc_PStr_]()},
	{"T177_doc_NStr_", reflect.TypeFor[T177_doc_NStr_]()},
	{"T178_doc_NList_", reflect.TypeFor[T178_doc_NList_]()},
	{"T179_doc_NList_items", reflect.TypeFor[T179_doc_NList_items]()},
	{"T180_doc_Tm_", reflect.TypeFor[T180_doc_Tm_]()},
	{"T181_enum_Str_", reflect.TypeFor[T181_enum_Str_]()},
	{"T182_enum_Int_", reflect.TypeFor[T182_enum_Int_]()},
	{"T183_enum_Flt_", reflect.TypeFor[T183_enum_Flt_]()},
	{"T184_enum_Bool_", reflect.TypeFor[T184_enum_Bool_]()},
	{"T185_enum_SStr_", reflect.TypeFor[T185_enum_SStr_]()},
	{"T186_enum_SStr_items", reflect.TypeFor[T186_enum_SStr_items]()},
	{"T187_enum_SInt_", reflect.TypeFor[T187_enum_SInt_]()},
	{"T188_enum_SInt_items", reflect.TypeFor[T188_enum_SInt_items]()},
	{"T189_enum_MInt_", reflect.TypeFor[T189_enum_MInt_]()},
	{"T190_enum_MInt_additionalProperties", reflect.TypeFor[T190_enum_MInt_additionalProperties]()},
	{"T191_enum_PStr_", reflect.TypeFor[T191_enum_PStr_]()},
	{"T192_enum_NStr_", reflect.TypeFor[T192_enum_NStr_]()},
	{"T193_enum_NList_", reflect.TypeFor[T193_enum_NList_]()},
	{"T194_enum_NList_items", reflect.TypeFor[T194_enum_NList_items]()},
	{"T195_enum_Tm_", reflect.TypeFor[T195_enum_Tm_]()},
	{"T196_const_Str_", reflect.TypeFor[T196_const_Str_]()},
	{"T197_const_Int_", reflect.TypeFor[T197_const_Int_]()},
	{"T198_const_Flt_", reflect.TypeFor[T198_const_Flt_]()},
	{"T199_const_Bool_", reflect.TypeFor[T199_const_Bool_]()},
	{"T200_const_SStr_", reflect.TypeFor[T200_const_SStr_]()},
	{"T201_const_SStr_items", reflect.TypeFor[T201_const_SStr_items]()},
	{"T202_const_SInt_", reflect.TypeFor[T202_const_SInt_]()},
	{"T203_const_SInt_items", reflect.TypeFor[T203_const_SInt_items]()},
	{"T204_const_MInt_", reflect.TypeFor[T204_const_MInt_]()},
	{"T205_const_MInt_additionalProperties", reflect.TypeFor[T205_const_MInt_additionalProperties]()},
	{"T206_const_PStr_", reflect.TypeFor[T206_const_PStr_]()},
	{"T207_const_NStr_", reflect.TypeFor[T207_const_NStr_]()},
	{"T208_const_NList_", reflect.TypeFor[T208_const_NList_]()},
	{"T209_const_NList_items", reflect.TypeFor[T209_const_NList_items]()},
	{"T210_const_Tm_", reflect.TypeFor[T210_const_Tm_]()},
	{"T211_default_Str_", reflect.TypeFor[T211_default_Str_]()},
	{"T212_default_Int_", reflect.TypeFor[T212_default_Int_]()},
	{"T213_default_Flt_", reflect.TypeFor[T213_default_Flt_]()},
	{"T214_default_Bool_", reflect.TypeFor[T214_default_Bool_]()},
	{"T215_default_SStr_", reflect.TypeFor[T215_default_SStr_]()},
	{"T216_default_SStr_items", reflect.TypeFor[T216_default_SStr_items]()},
	{"T217_default_SInt_", reflect.TypeFor[T217_default_SInt_]()},
	{"T218_default_SInt_items", reflect.TypeFor[T218_default_SInt_items]()},
	{"T219_default_MInt_", reflect.TypeFor[T219_default_MInt_]()},
	{"T220_default_MInt_additionalProperties", reflect.TypeFor[T220_default_MInt_additionalProperties]()},
	{"T221_default_PStr_", reflect.TypeFor[T221_default_PStr_]()},
	{"T222_default_NStr_", reflect.TypeFor[T222_default_NStr_]()},
	{"T223_default_NList_", reflect.TypeFor[T223_default_NList_]()},
	{"T224_default_NList_items", reflect.TypeFor[T224_default_NList_items]()},
	{"T225_default_Tm_", reflect.TypeFor[T225_default_Tm_]()},
	{"T226_example_Str_", reflect.TypeFor[T226_example_Str_]()},
	{"T227_example_Int_", reflect.TypeFor[T227_example_Int_]()},
	{"T228_example_Flt_", reflect.TypeFor[T228_example_Flt_]()},
	{"T229_example_Bool_", reflect.TypeFor[T229_example_Bool_]()},
	{"T230_example_SStr_", reflect.TypeFor[T230_example_SStr_]()},
	{"T231_example_SStr_items", reflect.TypeFor[T231_example_SStr_items]()},
	{"T232_example_SInt_", reflect.TypeFor[T232_example_SInt_]()},
	{"T233_example_SInt_items", reflect.TypeFor[T233_example_SInt_items]()},
	{"T234_example_MInt_", reflect.TypeFor[T234_example_MInt_]()},
	{"T235_example_MInt_additionalProperties", reflect.TypeFor[T235_example_MInt_additionalProperties]()},
	{"T236_example_PStr_", reflect.TypeFor[T236_example_PStr_]()},
	{"T237_example_NStr_", reflect.TypeFor[T237_example_NStr_]()},
	{"T238_example_NList_", reflect.TypeFor[T238_example_NList_]()},
	{"T239_example_NList_items", reflect.TypeFor[T239_example_NList_items]()},
	{"T240_example_Tm_", reflect.TypeFor[T240_example_Tm_]()},
	{"T241_examples_Str_", reflect.TypeFor[T241_examples_Str_]()},
	{"T242_examples_Int_", reflect.TypeFor[T242_examples_Int_]()},
	{"T243_examples_Flt_", reflect.TypeFor[T243_examples_Flt_]()},
	{"T244_examples_Bool_", reflect.TypeFor[T244_examples_Bool_]()},
	{"T245_examples_SStr_", reflect.TypeFor[T245_examples_SStr_]()},
	{"T246_examples_SStr_items", reflect.TypeFor[T246_examples_SStr_items]()},
	{"T247_examples_SInt_", reflect.TypeFor[T247_examples_SInt_]()},
	{"T248_examples_SInt_items", reflect.TypeFor[T248_examples_SInt_items]()},
	{"T249_examples_MInt_", reflect.TypeFor[T249_examples_MInt_]()},
	{"T250_examples_MInt_additionalProperties", reflect.TypeFor[T250_examples_MInt_additionalProperties]()},
	{"T251_examples_PStr_", reflect.TypeFor[T251_examples_PStr_]()},
	{"T252_examples_NStr_", reflect.TypeFor[T252_examples_NStr_]()},
	{"T253_examples_NList_", reflect.TypeFor[T253_examples_NList_]()},
	{"T254_examples_NList_items", reflect.TypeFor[T254_examples_NList_items]()},
	{"T255_examples_Tm_", reflect.TypeFor[T255_examples_Tm_]()},
	{"T256_readOnly_Str_", reflect.TypeFor[T256_readOnly_Str_]()},
	{"T257_readOnly_Int_", reflect.TypeFor[T257_readOnly_Int_]()},
	{"T258_readOnly_Flt_", reflect.TypeFor[T258_readOnly_Flt_]()},
	{"T259_readOnly_Bool_", reflect.TypeFor[T259_readOnly_Bool_]()},
	{"T260_readOnly_SStr_", reflect.TypeFor[T260_readOnly_SStr_]()},
	{"T261_readOnly_SStr_items", reflect.TypeFor[T261_readOnly_SStr_items]()},
	{"T262_readOnly_SInt_", reflect.TypeFor[T262_readOnly_SInt_]()},
	{"T263_readOnly_SInt_items", reflect.TypeFor[T263_readOnly_SInt_items]()},
	{"T264_readOnly_MInt_", reflect.TypeFor[T264_readOnly_MInt_]()},
	{"T265_readOnly_MInt_additionalProperties", reflect.TypeFor[T265_readOnly_MInt_additionalProperties]()},
	{"T266_readOnly_PStr_", reflect.TypeFor[T266_readOnly_PStr_]()},
	{"T267_readOnly_NStr_", reflect.TypeFor[T267_readOnly_NStr_]()},
	{"T268_readOnly_NList_", reflect.TypeFor[T268_readOnly_NList_]()},
	{"T269_readOnly_NList_items", reflect.TypeFor[T269_readOnly_NList_items]()},
	{"T270_readOnly_Tm_", reflect.TypeFor[T270_readOnly_Tm_]()},
	{"T271_writeOnly_Str_", reflect.TypeFor[T271_writeOnly_Str_]()},
	{"T272_writeOnly_Int_", reflect.TypeFor[T272_writeOnly_Int_]()},
	{"T273_writeOnly_Flt_", reflect.TypeFor[T273_writeOnly_Flt_]()},
	{"T274_writeOnly_Bool_", reflect.TypeFor[T274_writeOnly_Bool_]()},
	{"T275_writeOnly_SStr_", reflect.TypeFor[T275_writeOnly_SStr_]()},
	{"T276_writeOnly_SStr_items", reflect.TypeFor[T276_writeOnly_SStr_items]()},
	{"T277_writeOnly_SInt_", reflect.TypeFor[T277_writeOnly_SInt_]()},
	{"T278_writeOnly_SInt_items", reflect.TypeFor[T278_writeOnly_SInt_items]()},
	{"T279_writeOnly_MInt_", reflect.TypeFor[T279_writeOnly_MInt_]()},
	{"T280_writeOnly_MInt_additionalProperties", reflect.TypeFor[T280_writeOnly_MInt_additionalProperties]()},
	{"T281_writeOnly_PStr_", reflect.TypeFor[T281_writeOnly_PStr_]()},
	{"T282_writeOnly_NStr_", reflect.TypeFor[T282_writeOnly_NStr_]()},
	{"T283_writeOnly_NList_", reflect.TypeFor[T283_writeOnly_NList_]()},
	{"T284_writeOnly_NList_items", reflect.TypeFor[T284_writeOnly_NList_items]()},
	{"T285_writeOnly_Tm_", reflect.TypeFor[T285_writeOnly_Tm_]()},
	{"T286_deprecated_Str_", reflect.TypeFor[T286_deprecated_Str_]()},
	{"T287_deprecated_Int_", reflect.TypeFor[T287_deprecated_Int_]()},
	{"T288_deprecated_Flt_", reflect.TypeFor[T288_deprecated_Flt_]()},
	{"T289_deprecated_Bool_", reflect.TypeFor[T289_deprecated_Bool_]()},
	{"T290_deprecated_SStr_", reflect.TypeFor[T290_deprecated_SStr_]()},
	{"T291_deprecated_SStr_items", reflect.TypeFor[T291_deprecated_SStr_items]()},
	{"T292_deprecated_SInt_", reflect.TypeFor[T292_deprecated_SInt_]()},
	{"T293_deprecated_SInt_items", reflect.TypeFor[T293_deprecated_SInt_items]()},
	{"T294_deprecated_MInt_", reflect.TypeFor[T294_deprecated_MInt_]()},
	{"T295_deprecated_MInt_additionalProperties", reflect.TypeFor[T295_deprecated_MInt_additionalProperties]()},
	{"T296_deprecated_PStr_", reflect.TypeFor[T296_deprecated_PStr_]()},
	{"T297_deprecated_NStr_", reflect.TypeFor[T297_deprecated_NStr_]()},
	{"T298_deprecated_NList_", reflect.TypeFor[T298_deprecated_NList_]()},
	{"T299_deprecated_NList_items", reflect.TypeFor[T299_deprecated_NList_items]()},
	{"T300_deprecated_Tm_", reflect.TypeFor[T300_deprecated_Tm_]()},
	{"T301_minItems_Str_", reflect.TypeFor[T301_minItems_Str_]()},
	{"T302_minItems_Int_", reflect.TypeFor[T302_minItems_Int_]()},
	{"T303_minItems_Flt_", reflect.TypeFor[T303_minItems_Flt_]()},
	{"T304_minItems_Bool_", reflect.TypeFor[T304_minItems_Bool_]()},
	{"T305_minItems_SStr_", reflect.TypeFor[T305_minItems_SStr_]()},
	{"T306_minItems_SStr_items", reflect.TypeFor[T306_minItems_SStr_items]()},
	{"T307_minItems_SInt_", reflect.TypeFor[T307_minItems_SInt_]()},
	{"T308_minItems_SInt_items", reflect.TypeFor[T308_minItems_SInt_items]()},
	{"T309_minItems_MInt_", reflect.TypeFor[T309_minItems_MInt_]()},
	{"T310_minItems_MInt_additionalProperties", reflect.TypeFor[T310_minItems_MInt_additionalProperties]()},
	{"T311_minItems_PStr_", reflect.TypeFor[T311_minItems_PStr_]()},
	{"T312_minItems_NStr_", reflect.TypeFor[T312_minItems_NStr_]()},
	{"T313_minItems_NList_", reflect.TypeFor[T313_minItems_NList_]()},
	{"T314_minItems_NList_items", reflect.TypeFor[T314_minItems_NList_items]()},
	{"T315_minItems_Tm_", reflect.TypeFor[T315_minItems_Tm_]()},
	{"T316_maxItems_Str_", reflect.TypeFor[T316_maxItems_Str_]()},
	{"T317_maxItems_Int_", reflect.TypeFor[T317_maxItems_Int_]()},
	{"T318_maxItems_Flt_", reflect.TypeFor[T318_maxItems_Flt_]()},
	{"T319_maxItems_Bool_", reflect.TypeFor[T319_maxItems_Bool_]()},
	{"T320_maxItems_SStr_", reflect.TypeFor[T320_maxItems_SStr_]()},
	{"T321_maxItems_SStr_items", reflect.TypeFor[T321_maxItems_SStr_items]()},
	{"T322_maxItems_SInt_", reflect.TypeFor[T322_maxItems_SInt_]()},
	{"T323_maxItems_SInt_items", reflect.TypeFor[T323_maxItems_SInt_items]()},
	{"T324_maxItems_MInt_", reflect.TypeFor[T324_maxItems_MInt_]()},
	{"T325_maxItems_MInt_additionalProperties", reflect.TypeFor[T325_maxItems_MInt_additionalProperties]()},
	{"T326_maxItems_PStr_", reflect.TypeFor[T326_maxItems_PStr_]()},
	{"T327_maxItems_NStr_", reflect.TypeFor[T327_maxItems_NStr_]()},
	{"T328_maxItems_NList_", reflect.TypeFor[T328_maxItems_NList_]()},
	{"T329_maxItems_NList_items", reflect.TypeFor[T329_maxItems_NList_items]()},
	{"T330_maxItems_Tm_", reflect.TypeFor[T330_maxItems_Tm_]()},
	{"T331_uniqueItems_Str_", reflect.TypeFor[T331_uniqueItems_Str_]()},
	{"T332_uniqueItems_Int_", reflect.TypeFor[T332_uniqueItems_Int_]()},
	{"T333_uniqueItems_Flt_", reflect.TypeFor[T333_uniqueItems_Flt_]()},
	{"T334_uniqueItems_Bool_", reflect.TypeFor[T334_uniqueItems_Bool_]()},
	{"T335_uniqueItems_SStr_", reflect.TypeFor[T335_uniqueItems_SStr_]()},
	{"T336_uniqueItems_SStr_items", reflect.TypeFor[T336_uniqueItems_SStr_items]()},
	{"T337_uniqueItems_SInt_", reflect.TypeFor[T337_uniqueItems_SInt_]()},
	{"T338_uniqueItems_SInt_items", reflect.TypeFor[T338_uniqueItems_SInt_items]()},
	{"T339_uniqueItems_MInt_", reflect.TypeFor[T339_uniqueItems_MInt_]()},
	{"T340_uniqueItems_MInt_additionalProperties", reflect.TypeFor[T340_uniqueItems_MInt_additionalProperties]()},
	{"T341_uniqueItems_PStr_", reflect.TypeFor[T341_uniqueItems_PStr_]()},
	{"T342_uniqueItems_NStr_", reflect.TypeFor[T342_uniqueItems_NStr_]()},
	{"T343_uniqueItems_NList_", reflect.TypeFor[T343_uniqueItems_NList_]()},
	{"T344_uniqueItems_NList_items", reflect.TypeFor[T344_uniqueItems_NList_items]()},
	{"T345_uniqueItems_Tm_", reflect.TypeFor[T345_uniqueItems_Tm_]()},
	{"T346_minProperties_Str_", reflect.TypeFor[T346_minProperties_Str_]()},
	{"T347_minProperties_Int_", reflect.TypeFor[T347_minProperties_Int_]()},
	{"T348_minProperties_Flt_", reflect.TypeFor[T348_minProperties_Flt_]()},
	{"T349_minProperties_Bool_", reflect.TypeFor[T349_minProperties_Bool_]()},
	{"T350_minProperties_SStr_", reflect.TypeFor[T350_minProperties_SStr_]()},
	{"T351_minProperties_SStr_items", reflect.TypeFor[T351_minProperties_SStr_items]()},
	{"T352_minProperties_SInt_", reflect.TypeFor[T352_minProperties_SInt_]()},
	{"T353_minProperties_SInt_items", reflect.TypeFor[T353_minProperties_SInt_items]()},
	{"T354_minProperties_MInt_", reflect.TypeFor[T354_minProperties_MInt_]()},
	{"T355_minProperties_MInt_additionalProperties", reflect.TypeFor[T355_minProperties_MInt_additionalProperties]()},
	{"T356_minProperties_PStr_", reflect.TypeFor[T356_minProperties_PStr_]()},
	{"T357_minProperties_NStr_", reflect.TypeFor[T357_minProperties_NStr_]()},
	{"T358_minProperties_NList_", reflect.TypeFor[T358_minProperties_NList_]()},
	{"T359_minProperties_NList_items", reflect.TypeFor[T359_minProperties_NList_items]()},
	{"T360_minProperties_Tm_", reflect.TypeFor[T360_minProperties_Tm_]()},
	{"T361_maxProperties_Str_", reflect.TypeFor[T361_maxProperties_Str_]()},
	{"T362_maxProperties_Int_", reflect.TypeFor[T362_maxProperties_Int_]()},
	{"T363_maxProperties_Flt_", reflect.TypeFor[T363_maxProperties_Flt_]()},
	{"T364_maxProperties_Bool_", reflect.TypeFor[T364_maxProperties_Bool_]()},
	{"T365_maxProperties_SStr_", reflect.TypeFor[T365_maxProperties_SStr_]()},
	{"T366_maxProperties_SStr_items", reflect.TypeFor[T366_maxProperties_SStr_items]()},
	{"T367_maxProperties_SInt_", reflect.TypeFor[T367_maxProperties_SInt_]()},
	{"T368_maxProperties_SInt_items", reflect.TypeFor[T368_maxProperties_SInt_items]()},
	{"T369_maxProperties_MInt_", reflect.TypeFor[T369_maxProperties_MInt_]()},
	{"T370_maxProperties_MInt_additionalProperties", reflect.TypeFor[T370_maxProperties_MInt_additionalProperties]()},
	{"T371_maxProperties_PStr_", reflect.TypeFor[T371_maxProperties_PStr_]()},
	{"T372_maxProperties_NStr_", reflect.TypeFor[T372_maxProperties_NStr_]()},
	{"T373_maxProperties_NList_", reflect.TypeFor[T373_maxProperties_NList_]()},
	{"T374_maxProperties_NList_items", reflect.TypeFor[T374_maxProperties_NList_items]()},
	{"T375_maxProperties_Tm_", reflect.TypeFor[T375_maxProperties_Tm_]()},
	{"T376_contentEncoding_Str_", reflect.TypeFor[T376_contentEncoding_Str_]()},
	{"T377_contentEncoding_Int_", reflect.TypeFor[T377_contentEncoding_Int_]()},
	{"T378_contentEncoding_Flt_", reflect.TypeFor[T378_contentEncoding_Flt_]()},
	{"T379_contentEncoding_Bool_", reflect.TypeFor[T379_contentEncoding_Bool_]()},
	{"T380_contentEncoding_SStr_", reflect.TypeFor[T380_contentEncoding_SStr_]()},
	{"T381_contentEncoding_SStr_items", reflect.TypeFor[T381_contentEncoding_SStr_items]()},
	{"T382_contentEncoding_SInt_", reflect.TypeFor[T382_contentEncoding_SInt_]()},
	{"T383_contentEncoding_SInt_items", reflect.TypeFor[T383_contentEncoding_SInt_items]()},
	{"T384_contentEncoding_MInt_", reflect.TypeFor[T384_contentEncoding_MInt_]()},
	{"T385_contentEncoding_MInt_additionalProperties", reflect.TypeFor[T385_contentEncoding_MInt_additionalProperties]()},
	{"T386_contentEncoding_PStr_", reflect.TypeFor[T386_contentEncoding_PStr_]()},
	{"T387_contentEncoding_NStr_", reflect.TypeFor[T387_contentEncoding_NStr_]()},
	{"T388_contentEncoding_NList_", reflect.TypeFor[T388_contentEncoding_NList_]()},
	{"T389_contentEncoding_NList_items", reflect.TypeFor[T389_contentEncoding_NList_items]()},
	{"T390_contentEncoding_Tm_", reflect.TypeFor[T390_contentEncoding_Tm_]()},
	{"T391_contentMediaType_Str_", reflect.TypeFor[T391_contentMediaType_Str_]()},
	{"T392_contentMediaType_Int_", reflect.TypeFor[T392_contentMediaType_Int_]()},
	{"T393_contentMediaType_Flt_", reflect.TypeFor[T393_contentMediaType_Flt_]()},
	{"T394_contentMediaType_Bool_", reflect.TypeFor[T394_contentMediaType_Bool_]()},
	{"T395_contentMediaType_SStr_", reflect.TypeFor[T395_contentMediaType_SStr_]()},
	{"T396_contentMediaType_SStr_items", reflect.TypeFor[T396_contentMediaType_SStr_items]()},
	{"T397_contentMediaType_SInt_", reflect.TypeFor[T397_contentMediaType_SInt_]()},
	{"T398_contentMediaType_SInt_items", reflect.TypeFor[T398_contentMediaType_SInt_items]()},
	{"T399_contentMediaType_MInt_", reflect.TypeFor[T399_contentMediaType_MInt_]()},
	{"T400_contentMediaType_MInt_additionalProperties", reflect.TypeFor[T400_contentMediaType_MInt_additionalProperties]()},
	{"T401_contentMediaType_PStr_", reflect.TypeFor[T401_contentMediaType_PStr_]()},
	{"T402_contentMediaType_NStr_", reflect.TypeFor[T402_contentMediaType_NStr_]()},
	{"T403_contentMediaType_NList_", reflect.TypeFor[T403_contentMediaType_NList_]()},
	{"T404_contentMediaType_NList_items", reflect.TypeFor[T404_contentMediaType_NList_items]()},
	{"T405_contentMediaType_Tm_", reflect.TypeFor[T405_contentMediaType_Tm_]()},
	{"T406_nullable_Str_", reflect.TypeFor[T406_nullable_Str_]()},
	{"T407_nullable_Int_", reflect.TypeFor[T407_nullable_Int_]()},
	{"T408_nullable_Flt_", reflect.TypeFor[T408_nullable_Flt_]()},
	{"T409_nullable_Bool_", reflect.TypeFor[T409_nullable_Bool_]()},
	{"T410_nullable_SStr_", reflect.TypeFor[T410_nullable_SStr_]()},
	{"T411_nullable_SStr_items", reflect.TypeFor[T411_nullable_SStr_items]()},
	{"T412_nullable_SInt_", reflect.TypeFor[T412_nullable_SInt_]()},
	{"T413_nullable_SInt_items", reflect.TypeFor[T413_nullable_SInt_items]()},
	{"T414_nullable_MInt_", reflect.TypeFor[T414_nullable_MInt_]()},
	{"T415_nullable_MInt_additionalProperties", reflect.TypeFor[T415_nullable_MInt_additionalProperties]()},
	{"T416_nullable_PStr_", reflect.TypeFor[T416_nullable_PStr_]()},
	{"T417_nullable_NStr_", reflect.TypeFor[T417_nullable_NStr_]()},
	{"T418_nullable_NList_", reflect.TypeFor[T418_nullable_NList_]()},
	{"T419_nullable_NList_items", reflect.TypeFor[T419_nullable_NList_items]()},
	{"T420_nullable_Tm_", reflect.TypeFor[T420_nullable_Tm_]()},
	{"T421_required_Str_", reflect.TypeFor[T421_required_Str_]()},
	{"T422_required_Int_", reflect.TypeFor[T422_required_Int_]()},
	{"T423_required_Flt_", reflect.TypeFor[T423_required_Flt_]()},
	{"T424_required_Bool_", reflect.TypeFor[T424_required_Bool_]()},
	{"T425_required_SStr_", reflect.TypeFor[T425_required_SStr_]()},
	{"T426_required_SStr_items", reflect.TypeFor[T426_required_SStr_items]()},
	{"T427_required_SInt_", reflect.TypeFor[T427_required_SInt_]()},
	{"T428_required_SInt_items", reflect.TypeFor[T428_required_SInt_items]()},
	{"T429_required_MInt_", reflect.TypeFor[T429_required_MInt_]()},
	{"T430_required_MInt_additionalProperties", reflect.TypeFor[T430_required_MInt_additionalProperties]()},
	{"T431_required_PStr_", reflect.TypeFor[T431_required_PStr_]()},
	{"T432_required_NStr_", reflect.TypeFor[T432_required_NStr_]()},
	{"T433_required_NList_", reflect.TypeFor[T433_required_NList_]()},
	{"T434_required_NList_items", reflect.TypeFor[T434_required_NList_items]()},
	{"T435_required_Tm_", reflect.TypeFor[T435_required_Tm_]()},
	{"T436_xext_Str_", reflect.TypeFor[T436_xext_Str_]()},
	{"T437_xext_Int_", reflect.TypeFor[T437_xext_Int_]()},
	{"T438_xext_Flt_", reflect.TypeFor[T438_xext_Flt_]()},
	{"T439_xext_Bool_", reflect.TypeFor[T439_xext_Bool_]()},
	{"T440_xext_SStr_", reflect.TypeFor[T440_xext_SStr_]()},
	{"T441_xext_SStr_items", reflect.TypeFor[T441_xext_SStr_items]()},
	{"T442_xext_SInt_", reflect.TypeFor[T442_xext_SInt_]()},
	{"T443_xext_SInt_items", reflect.TypeFor[T443_xext_SInt_items]()},
	{"T444_xext_MInt_", reflect.TypeFor[T444_xext_MInt_]()},
	{"T445_xext_MInt_additionalProperties", reflect.TypeFor[T445_xext_MInt_additionalProperties]()},
	{"T446_xext_PStr_", reflect.TypeFor[T446_xext_PStr_]()},
	{"T447_xext_NStr_", reflect.TypeFor[T447_xext_NStr_]()},
	{"T448_xext_NList_", reflect.TypeFor[T448_xext_NList_]()},
	{"T449_xext_NList_items", reflect.TypeFor[T449_xext_NList_items]()},
	{"T450_xext_Tm_", reflect.TypeFor[T450_xext_Tm_]()},
	{"T451_enum_Null_", reflect.TypeFor[T451_enum_Null_]()},
	{"T452_enum_SNull_items", reflect.TypeFor[T452_enum_SNull_items]()},
	{"T453_enum_MNull_additionalProperties", reflect.TypeFor[T453_enum_MNull_additionalProperties]()},
	{"T454_const_Null_", reflect.TypeFor[T454_const_Null_]()},
	{"T455_const_SNull_items", reflect.TypeFor[T455_const_SNull_items]()},
	{"T456_const_MNull_additionalProperties", reflect.TypeFor[T456_const_MNull_additionalProperties]()},
	{"T457_default_Null_", reflect.TypeFor[T457_default_Null_]()},
	{"T458_default_SNull_items", reflect.TypeFor[T458_default_SNull_items]()},
	{"T459_default_MNull_additionalProperties", reflect.TypeFor[T459_default_MNull_additionalProperties]()},
	{"T460_example_Null_", reflect.TypeFor[T460_example_Null_]()},
	{"T461_example_SNull_items", reflect.TypeFor[T461_example_SNull_items]()},
	{"T462_example_MNull_additionalProperties", reflect.TypeFor[T462_example_MNull_additionalProperties]()},
	{"T463_examples_Null_", reflect.TypeFor[T463_examples_Null_]()},
	{"T464_examples_SNull_items", reflect.TypeFor[T464_examples_SNull_items]()},
	{"T465_examples_MNull_additionalProperties", reflect.TypeFor[T465_examples_MNull_additionalProperties]()},
	{"T466_enum_SInt_array", reflect.TypeFor[T466_enum_SInt_array]()},
	{"T467_enum_MInt_array", reflect.TypeFor[T467_enum_MInt_array]()},
	{"T468_maximum_SPPEnum_items", reflect.TypeFor[T468_maximum_SPPEnum_items]()},
	{"T469_maximum_MPPEnum_additionalProperties", reflect.TypeFor[T469_maximum_MPPEnum_additionalProperties]()},
	{"T470_maxLength_Null_", reflect.TypeFor[T470_maxLength_Null_]()},
	{"T471_minimum_Null_", reflect.TypeFor[T471_minimum_Null_]()},
	{"T472_maxLength_Null_items", reflect.TypeFor[T472_maxLength_Null_items]()},
	{"T473_default_Null_additionalProperties", reflect.TypeFor[T473_default_Null_additionalProperties]()},
	{"T474_minimum_SNull_items", reflect.TypeFor[T474_minimum_SNull_items]()},
	{"T475_maximum_MNull_additionalProperties", reflect.TypeFor[T475_maximum_MNull_additionalProperties]()},
	{"T476_enum_Null_bare", reflect.TypeFor[T476_enum_Null_bare]()},
}
