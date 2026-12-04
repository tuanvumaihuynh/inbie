import SwiftUI

struct MainView: View {
    let model: CoreModel

    var body: some View {
        NavigationSplitView {
            SpaceList(spaces: model.loaded?.config.spaces ?? [])
                .navigationSplitViewColumnWidth(min: 180, ideal: 220, max: 320)
        } detail: {
            CoreView(model: model)
                .navigationTitle("Core")
        }
        .frame(minWidth: 640, minHeight: 360)
    }
}
