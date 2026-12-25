const std = @import("std");

/// fetchStatus attempts an HTTP GET request to the given URL string.
/// Returns the HTTP status if successful, or null on network/parsing error.
fn fetchStatus(client: *std.http.Client, url_str: []const u8) ?std.http.Status {
    const uri = std.Uri.parse(url_str) catch return null;
    const res = client.fetch(.{
        .location = .{ .uri = uri },
        .method = .GET,
    }) catch return null;
    return res.status;
}

pub fn main(init: std.process.Init) u8 {
    const args = init.minimal.args.toSlice(init.arena.allocator()) catch {
        return 1;
    };

    var target_url: []const u8 = "http://127.0.0.1:8080/api/ping";
    if (args.len > 1) {
        target_url = args[1];
    }

    var client: std.http.Client = .{
        .allocator = init.gpa,
        .io = init.io,
    };
    defer client.deinit();

    const status_opt = fetchStatus(&client, target_url);

    if (status_opt) |status| {
        const code = @intFromEnum(status);
        if (code < 400) {
            return 0;
        }
        if (status == .not_found) {
            const fallback_url = "http://127.0.0.1:8080/api/ping";
            if (!std.mem.eql(u8, target_url, fallback_url)) {
                if (fetchStatus(&client, fallback_url)) |fb_status| {
                    if (@intFromEnum(fb_status) < 400) {
                        return 0;
                    }
                }
            }
        }
    }

    return 1;
}
