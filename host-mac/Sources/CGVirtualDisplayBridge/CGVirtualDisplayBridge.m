#import "CGVirtualDisplayBridge.h"

BOOL DuoVirtualDisplayAvailable(void) {
    return NSClassFromString(@"CGVirtualDisplay") && NSClassFromString(@"CGVirtualDisplayDescriptor")
        && NSClassFromString(@"CGVirtualDisplayMode") && NSClassFromString(@"CGVirtualDisplaySettings")
        && [NSClassFromString(@"CGVirtualDisplay") instancesRespondToSelector:@selector(applySettings:)];
}
