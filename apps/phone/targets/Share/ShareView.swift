import SwiftUI

// The sheet's screens: the form (To, Attached, Message), the chat picker, and the two empty ends (no agents, not paired).
struct ShareView: View {
  @ObservedObject var model: ShareModel

  var body: some View {
    NavigationStack {
      content
        .navigationTitle("Handline")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .cancellationAction) { Button("Cancel") { model.cancel() } }
          if model.phase != .unpaired {
            ToolbarItem(placement: .confirmationAction) {
              if model.sending {
                ProgressView()
              } else {
                Button("Send") { model.send() }.fontWeight(.semibold).disabled(!model.canSend)
              }
            }
          }
        }
    }
  }

  @ViewBuilder private var content: some View {
    switch model.phase {
    case .loading: ProgressView()
    case .unpaired:
      Ended(
        symbol: "link", title: "Pair this iPhone first", text: "Open Handline, pair it with your Mac, then share again.",
        action: ("Open Handline", model.openApp))
    case .empty:
      Ended(symbol: "person.2", title: "No agents yet", text: "Add an agent in Handline on your Mac, then share again.", action: nil)
    case .ready: ShareForm(model: model)
    }
  }
}

private struct ShareForm: View {
  @ObservedObject var model: ShareModel

  var body: some View {
    List {
      Section {
        NavigationLink {
          ChatPicker(model: model)
        } label: {
          HStack(spacing: 12) {
            Text("To").foregroundStyle(.secondary)
            if let chosen = model.chosen {
              Avatar(name: chosen.name)
              VStack(alignment: .leading, spacing: 1) {
                Text(chosen.name)
                Text(chosen.workspace).font(.caption).foregroundStyle(.secondary)
              }
            }
          }
        }
      }
      if !model.items.isEmpty {
        Section("Attached") {
          ForEach(model.items) { Tile(item: $0) }
        }
      }
      Section("Message") {
        TextField("Add a message", text: $model.message, axis: .vertical).lineLimit(3...8)
      }
    }
  }
}

private struct ChatPicker: View {
  @ObservedObject var model: ShareModel
  @Environment(\.dismiss) private var dismiss
  @State private var query = ""

  private var found: [Target] {
    query.isEmpty ? model.targets : model.targets.filter { "\($0.name) \($0.workspace)".localizedCaseInsensitiveContains(query) }
  }

  var body: some View {
    List {
      if query.isEmpty {
        Section("Recent") { ForEach(model.recent) { row($0) } }
      }
      ForEach(Dictionary(grouping: found, by: \.workspace).sorted { $0.key < $1.key }, id: \.key) { space, list in
        Section(space) { ForEach(list.sorted { $0.name < $1.name }) { row($0) } }
      }
    }
    .searchable(text: $query, placement: .navigationBarDrawer(displayMode: .always), prompt: "Search agents")
    .navigationTitle("Send to")
    .navigationBarTitleDisplayMode(.inline)
  }

  private func row(_ target: Target) -> some View {
    Button {
      model.chosen = target
      dismiss()
    } label: {
      HStack(spacing: 12) {
        Avatar(name: target.name)
        VStack(alignment: .leading, spacing: 1) {
          Text(target.name)
          if query.isEmpty { Text(target.workspace).font(.caption).foregroundStyle(.secondary) }
        }
        Spacer()
        if model.chosen == target { Image(systemName: "checkmark").foregroundStyle(.tint) }
      }
    }
    .foregroundStyle(.primary)
  }
}

private struct Tile: View {
  let item: Shared

  var body: some View {
    HStack(spacing: 12) {
      icon.frame(width: 40, height: 40).clipShape(RoundedRectangle(cornerRadius: 8))
      VStack(alignment: .leading, spacing: 1) {
        Text(item.name).lineLimit(1)
        Text(item.detail).font(.caption).foregroundStyle(.secondary).lineLimit(1)
      }
    }
  }

  @ViewBuilder private var icon: some View {
    if item.kind == .image, let path = item.path, let picture = UIImage(contentsOfFile: path) {
      Image(uiImage: picture).resizable().scaledToFill()
    } else {
      ZStack {
        Color(.secondarySystemFill)
        if item.kind == .link {
          Image(systemName: "link").foregroundStyle(.tint)
        } else {
          Text(kind).font(.system(size: 10, weight: .bold)).foregroundStyle(.secondary)
        }
      }
    }
  }

  private var kind: String { String((item.name.split(separator: ".").last ?? "FILE").uppercased().prefix(4)) }
}

private struct Avatar: View {
  let name: String
  private static let colors: [Color] = [.orange, .blue, .purple, .green, .red, .teal, .indigo, .pink]

  var body: some View {
    Text(String(name.prefix(1)).uppercased())
      .font(.system(size: 13, weight: .bold)).foregroundStyle(.white)
      .frame(width: 28, height: 28)
      .background(Self.colors[abs(name.unicodeScalars.reduce(0) { $0 &+ Int($1.value) }) % Self.colors.count], in: Circle())
  }
}

private struct Ended: View {
  let symbol: String
  let title: String
  let text: String
  let action: (String, () -> Void)?

  var body: some View {
    VStack(spacing: 12) {
      Image(systemName: symbol).font(.title2).foregroundStyle(.secondary).frame(width: 56, height: 56)
        .background(Color(.secondarySystemFill), in: RoundedRectangle(cornerRadius: 14))
      Text(title).font(.title3.bold())
      Text(text).font(.subheadline).foregroundStyle(.secondary).multilineTextAlignment(.center)
      if let action {
        Button(action.0, action: action.1).buttonStyle(.borderedProminent).controlSize(.large).padding(.top, 8)
      }
    }
    .padding(.horizontal, 32)
  }
}
