const std = @import("std");

/// fetchStatus attempts an HTTP GET request to the given URL string.
/// Returns the HTTP status if successful, or null on network/parsing error.
fn fetchStatus(client: *std.http.Client, url_str: []const u8) ?std.http.Status {
    const uri = std.Uri.parse(url_str) catch return null;
    const res = client.fetch(.{
        .location = .{ .uri = uri },
        .method = .GET,
        .response_storage = .{ .ignore = {} },
    }) catch return null;
    return res.status;
}

pub fn main() void {
    var gpa = std.heap.GeneralPurposeAllocator(.{}){};
    defer _ = gpa.deinit();
    const allocator = gpa.allocator();

    const args = std.process.argsAlloc(allocator) catch {
        std.process.exit(1);
    };
    defer std.process.argsFree(allocator, args);

    var target_url: []const u8 = "http://127.0.0.1:8080/api/ping";
    if (args.len > 1) {
        target_url = args[1];
    }

    var client = std.http.Client{ .allocator = allocator };
    defer client.deinit();

    const status_opt = fetchStatus(&client, target_url);

    if (status_opt) |status| {
        const code = @intFromEnum(status);
        if (code < 400) {
            std.process.exit(0);
        }
        if (status == .not_found) {
            const fallback_url = "http://127.0.0.1:8080/api/ping";
            if (!std.mem.eql(u8, target_url, fallback_url)) {
                if (fetchStatus(&client, fallback_url)) |fb_status| {
                    if (@intFromEnum(fb_status) < 400) {
                        std.process.exit(0);
                    }
                }
            }
        }
    }

    std.process.exit(1);
}
