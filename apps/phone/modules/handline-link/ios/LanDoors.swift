import Foundation
import Network
import Phone

// Finds the computer on this network when none of its stored addresses answers. An app may not send multicast itself, so the system
// browses Bonjour for _handline._tcp; each service whose fp record is the one asked for is resolved to its IPv4 address. Go dials
// those, and the certificate decides who answered.
final class LanDoors: NSObject, PhoneLANProtocol {
  func heard(_ fp: String?, millis: Int64) -> String {
    let wanted = (fp ?? "").lowercased()
    let queue = DispatchQueue(label: "dev.handline.phone.lan")
    let found = DispatchSemaphore(value: 0)
    var doors: [[String: String]] = []
    var seen = Set<NWEndpoint>()
    var resolving: [NWConnection] = []

    let browser = NWBrowser(for: .bonjourWithTXTRecord(type: "_handline._tcp", domain: nil), using: .tcp)
    browser.browseResultsChangedHandler = { results, _ in
      for result in results where !seen.contains(result.endpoint) {
        guard case .bonjour(let record) = result.metadata, let said = record["fp"], said.lowercased() == wanted else { continue }
        seen.insert(result.endpoint)
        // Only a connection tells the address a service stands for.
        let params = NWParameters.tcp
        (params.defaultProtocolStack.internetProtocol as? NWProtocolIP.Options)?.version = .v4
        let connection = NWConnection(to: result.endpoint, using: params)
        resolving.append(connection)
        connection.stateUpdateHandler = { [weak connection] state in
          guard case .ready = state, case .hostPort(.ipv4(let ip), let port) = connection?.currentPath?.remoteEndpoint else { return }
          let host = ip.rawValue.map { String($0) }.joined(separator: ".")
          doors.append(["addr": "\(host):\(port.rawValue)", "fp": wanted])
          connection?.cancel()
          found.signal()
        }
        connection.start(queue: queue)
      }
    }
    browser.start(queue: queue)
    // Any host can name the fingerprint, so the first to answer may not be the computer: the others get a moment too.
    if found.wait(timeout: .now() + .milliseconds(Int(millis))) == .success { Thread.sleep(forTimeInterval: 0.3) }

    return queue.sync {
      browser.cancel()
      resolving.forEach { $0.cancel() }
      let data = try? JSONSerialization.data(withJSONObject: doors)
      return data.flatMap { String(data: $0, encoding: .utf8) } ?? "[]"
    }
  }
}
