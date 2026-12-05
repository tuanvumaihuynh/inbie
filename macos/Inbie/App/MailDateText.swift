import Foundation

struct MailDateText {
    var now = Date.now
    var calendar = Calendar.current
    var locale = Locale.current

    func short(_ date: Date) -> String {
        calendar.isDate(date, inSameDayAs: now) ? time(date) : day(date)
    }

    func long(_ date: Date) -> String {
        let day = calendar.isDate(date, inSameDayAs: now) ? "Today" : day(date)
        return "\(day) at \(time(date))"
    }

    private var style: Date.FormatStyle {
        Date.FormatStyle(locale: locale, calendar: calendar, timeZone: calendar.timeZone)
    }

    private func day(_ date: Date) -> String {
        if let yesterday = calendar.date(byAdding: .day, value: -1, to: now),
            calendar.isDate(date, inSameDayAs: yesterday)
        {
            return "Yesterday"
        }
        if calendar.isDate(date, equalTo: now, toGranularity: .year) {
            return date.formatted(style.month(.abbreviated).day())
        }
        return date.formatted(style.year().month(.defaultDigits).day())
    }

    private func time(_ date: Date) -> String {
        date.formatted(style.hour().minute())
    }
}
