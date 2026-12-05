import Foundation

/// One message of a Connect stream: its flags, its length, and its bytes.
func envelope(_ message: Data, flags: UInt8 = 0) -> Data {
    var data = Data([flags])
    withUnsafeBytes(of: UInt32(message.count).bigEndian) { data.append(contentsOf: $0) }
    data.append(message)
    return data
}
