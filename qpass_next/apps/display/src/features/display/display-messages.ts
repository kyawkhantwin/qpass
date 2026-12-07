export const displayMessages = {
  en: {
    calling: "Now Calling Tickets",
    serving: "Now Serving Tickets",
    upNext: "Up next",
    noCalling: "No tickets being called",
    noServing: "No tickets in service",
    noWaiting: "No tickets waiting",
    moreWaiting: (count: number) => `+${count} more waiting`,
    instruction: "When called, please proceed to your counter.",
  },
  my: {
    calling: "လက်ရှိ ခေါ်ဆိုနေသော လက်မှတ်များ",
    serving: "လက်ရှိ ဝန်ဆောင်မှုပေးနေသော လက်မှတ်များ",
    upNext: "ဆက်လက်ခေါ်ဆိုမည့် နံပါတ်များ",
    noCalling: "ခေါ်ဆိုနေသော လက်မှတ် မရှိပါ",
    noServing: "ဝန်ဆောင်မှုပေးနေသော လက်မှတ် မရှိပါ",
    noWaiting: "စောင့်ဆိုင်းနေသော လက်မှတ် မရှိပါ။",
    moreWaiting: (count: number) => `နောက်ထပ် ${count} ဦး စောင့်ဆိုင်းနေပါသည်။`,
    instruction: "နံပါတ်ခေါ်ဆိုပါက သတ်မှတ်ကောင်တာသို့ ကြွရောက်ပေးပါ။",
  },
}
