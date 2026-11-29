// Supplier amounts are strings. This describes their evidence-backed unit; it
// never converts a legacy amount, applies FX, rounds, or coerces to JS Number.
export type ProviderCostUnit = {currency:string;amountBasis:'legacy_units'|'currency_minor';minorExponent:number|null};
export function providerCostGroupKey(value:ProviderCostUnit):string{return JSON.stringify([value.currency,value.amountBasis,value.minorExponent]);}
export function providerCostUnitLabel(value:ProviderCostUnit,locale:string):string{
 const zh=locale==='zh-CN';
 if(value.amountBasis==='legacy_units')return zh?'原始单位（精度未注明）':'Original units (precision unspecified)';
 const exponent=value.minorExponent;
 if(exponent===null)return zh?'账单单位待核验':'Billing unit not yet verified';
 if(!Number.isSafeInteger(exponent)||exponent<0||exponent>9)throw Error('Invalid verified currency unit');
 const unit=exponent===0?'1':`0.${'0'.repeat(exponent-1)}1`;
 return zh?`每单位 ${unit} ${value.currency}`:`Each unit = ${unit} ${value.currency}`;
}
